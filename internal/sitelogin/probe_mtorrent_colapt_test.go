package sitelogin

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	v2 "github.com/sunerpy/pt-tools/site/v2"
)

func TestClassifyMTorrentResult_ColaPTMissingLastAccess(t *testing.T) {
	res := classifyMTorrentResult(v2.UserInfo{
		Site:       "colapt",
		Username:   "sample_user",
		LastAccess: 0,
	}, nil)
	require.NotNil(t, res)
	assert.Equal(t, UNSUPPORTED, res.Status)
	assert.Equal(t, ProbeSourceHTTPAPIKey, res.Source)

	// Other MTorrent sites still report PARSE_ERROR when LastAccess is missing.
	other := classifyMTorrentResult(v2.UserInfo{
		Site:       "mteam",
		Username:   "sample_user",
		LastAccess: 0,
	}, nil)
	require.NotNil(t, other)
	assert.Equal(t, PARSE_ERROR, other.Status)
}
