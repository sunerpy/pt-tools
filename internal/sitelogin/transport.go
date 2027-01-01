package sitelogin

import (
	"context"
	"errors"
	"fmt"

	v2 "github.com/sunerpy/pt-tools/site/v2"
)

// Transport abstracts how a probe fetches user info from a PT site.
//
// Metis AP-3: dispatcher uses a transport-pluggable single probe, not parallel
// dual probes. ProbeWithFallback selects at most one fallback after the primary
// result is classified as fallback-eligible.
type Transport interface {
	Name() string
	FetchUserInfo(ctx context.Context, def *v2.SiteDefinition, site v2.Site, clock Clock) (*ProbeResult, error)
}

// HTTPTransport delegates to the existing schema-specific probe functions.
type HTTPTransport struct{}

func (HTTPTransport) Name() string { return "http" }

func (HTTPTransport) FetchUserInfo(ctx context.Context, def *v2.SiteDefinition, site v2.Site, clock Clock) (*ProbeResult, error) {
	if def == nil {
		return &ProbeResult{Status: UNKNOWN, Diagnostic: "nil site definition"}, nil
	}

	switch def.Schema {
	case v2.SchemaNexusPHP:
		info, err := site.GetUserInfo(ctx)
		// 只少了几页（质询、网络错误）而用户名到手了：登录是好的，按取到的部分判断
		err = v2.IgnorePartial(info, err)
		result, _ := classifyNexusPHPResult(info, err, clock, ProbeSourceHTTPCookie)
		return withNexusPHPAccessFallback(result, info, err, clock), nil
	case v2.SchemaHDDolby, v2.SchemaIPTorrents, v2.SchemaFireFly, v2.SchemaTTG:
		// IPTorrents 的驱动从资料页「Last seen」、FireFly（Star-space）的驱动从用户详情页「最近访问」、TTG 的驱动从
		// 用户详情页「上次访问」取最近访问时间，取不到就是解析失败，不用 NexusPHP 的按探测时间兜底
		return ProbeNexusPHP(ctx, site, clock, ProbeSourceHTTPCookie)
	case v2.SchemaGayTorrent:
		return ProbeNexusPHP(ctx, site, clock, ProbeSourceHTTPCookie)
	case v2.SchemaRousi, v2.SchemaPigGo:
		// 猪猪的驱动用存取令牌读实验室接口的 /me：接口给了最近访问时间才算探测成功，不按探测时间兜底
		return ProbeNexusPHP(ctx, site, clock, ProbeSourceHTTPAPIKey)
	case v2.SchemaMTorrent:
		return ProbeMTorrent(ctx, site, clock)
	case v2.SchemaGazelle:
		return ProbeGazelle(ctx, site, clock)
	case v2.SchemaUnit3D:
		return ProbeUnit3D(ctx, site, clock)
	default:
		return &ProbeResult{Status: UNKNOWN, Diagnostic: fmt.Sprintf("unknown schema: %s", def.Schema)}, nil
	}
}

// ClassifyUserInfo 按站点架构把一次用户信息获取的结果归类，HTTP 主通道与 UserInfoService 主通道共用。
func ClassifyUserInfo(def *v2.SiteDefinition, info v2.UserInfo, err error, clock Clock) *ProbeResult {
	if def == nil {
		return &ProbeResult{Status: UNKNOWN, Diagnostic: "nil site definition"}
	}
	err = v2.IgnorePartial(info, err)
	switch def.Schema {
	case v2.SchemaNexusPHP:
		result, _ := classifyNexusPHPResult(info, err, clock, ProbeSourceHTTPCookie)
		return withNexusPHPAccessFallback(result, info, err, clock)
	case v2.SchemaHDDolby, v2.SchemaIPTorrents, v2.SchemaFireFly, v2.SchemaTTG:
		result, _ := classifyNexusPHPResult(info, err, clock, ProbeSourceHTTPCookie)
		return result
	case v2.SchemaGayTorrent:
		result, _ := classifyNexusPHPResult(info, err, clock, ProbeSourceHTTPCookie)
		return result
	case v2.SchemaRousi, v2.SchemaPigGo:
		result, _ := classifyNexusPHPResult(info, err, clock, ProbeSourceHTTPAPIKey)
		return result
	case v2.SchemaMTorrent:
		return classifyMTorrentResult(info, err)
	case v2.SchemaGazelle:
		return classifyGazelleResult(info, err)
	case v2.SchemaUnit3D:
		return classifyUnit3DResult(info, err)
	default:
		return &ProbeResult{Status: UNKNOWN, Diagnostic: fmt.Sprintf("unknown schema: %s", def.Schema)}
	}
}

// UserInfoFetcher 取回并保存站点的用户信息，即 v2.UserInfoService 的 FetchAndSave。
type UserInfoFetcher interface {
	FetchAndSave(ctx context.Context, siteID string) (v2.UserInfo, error)
}

// UserInfoServiceTransport 经 UserInfoService 探测：用与搜索共用的站点实例和限速器取用户信息，
// 取到的数据同时写入用户统计。它忽略 FetchUserInfo 的 site 参数，按 SiteID 取已注册的实例。
type UserInfoServiceTransport struct {
	Service UserInfoFetcher
	SiteID  string
}

func (UserInfoServiceTransport) Name() string { return "userinfo" }

func (t UserInfoServiceTransport) FetchUserInfo(ctx context.Context, def *v2.SiteDefinition, _ v2.Site, clock Clock) (*ProbeResult, error) {
	if t.Service == nil {
		return &ProbeResult{Status: UNKNOWN, Diagnostic: "user info service is nil"}, nil
	}
	info, err := t.Service.FetchAndSave(ctx, t.SiteID)
	switch {
	case errors.Is(err, v2.ErrUserInfoPersist):
		// 站点可达，只是统计记录没保存成功：按取回的数据判断站点状态。先于 ErrSiteNotFound 判断，
		// 因为仓库报的「找不到站点」也可能包在保存失败的错误链里。
		sLogger().Warnw("probe_userinfo_persist_failed", "site_name", t.SiteID, "err", err)
		err = nil
	case errors.Is(err, v2.ErrSiteNotFound):
		return &ProbeResult{Status: NOT_CONFIGURED, Diagnostic: "站点没有注册到用户信息服务：凭证缺失或站点实例创建失败"}, nil
	case errors.Is(err, v2.ErrEmptyUsername):
		return &ProbeResult{Status: PARSE_ERROR, Diagnostic: diagNoUsername}, nil
	}
	return ClassifyUserInfo(def, info, err, clock), nil
}
