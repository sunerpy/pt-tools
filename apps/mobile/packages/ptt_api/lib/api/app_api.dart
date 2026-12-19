//
// AUTO-GENERATED FILE, DO NOT MODIFY!
//
// @dart=2.18

// ignore_for_file: unused_element, unused_import
// ignore_for_file: always_put_required_named_parameters_first
// ignore_for_file: constant_identifier_names
// ignore_for_file: lines_longer_than_80_chars

part of openapi.api;


class AppApi {
  AppApi([ApiClient? apiClient]) : apiClient = apiClient ?? defaultApiClient;

  final ApiClient apiClient;

  /// 保存一次改动（要 app:config 与 app:write）：按现状重新算一遍再保存，回改完的样子
  ///
  /// Note: This method returns the HTTP [Response].
  ///
  /// Parameters:
  ///
  /// * [String] resource (required):
  ///   配置的名字，例如 global、downloaders、sites、rss（GET /config 列出全部）
  ///
  /// * [AppConfigChange] appConfigChange (required):
  Future<Response> applyConfigChangeWithHttpInfo(String resource, AppConfigChange appConfigChange, { Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/config/{resource}/changes'
      .replaceAll('{resource}', resource);

    // ignore: prefer_final_locals
    Object? postBody = appConfigChange;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    const contentTypes = <String>['application/json'];


    return apiClient.invokeAPI(
      path,
      'POST',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// 保存一次改动（要 app:config 与 app:write）：按现状重新算一遍再保存，回改完的样子
  ///
  /// Parameters:
  ///
  /// * [String] resource (required):
  ///   配置的名字，例如 global、downloaders、sites、rss（GET /config 列出全部）
  ///
  /// * [AppConfigChange] appConfigChange (required):
  Future<AppConfigResult?> applyConfigChange(String resource, AppConfigChange appConfigChange, { Future<void>? abortTrigger, }) async {
    final response = await applyConfigChangeWithHttpInfo(resource, appConfigChange, abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      return await apiClient.deserializeAsync(await _decodeBodyBytes(response), 'AppConfigResult',) as AppConfigResult;

    }
    return null;
  }

  /// 立即签到
  ///
  /// Note: This method returns the HTTP [Response].
  ///
  /// Parameters:
  ///
  /// * [String] site (required):
  Future<Response> attendSiteWithHttpInfo(String site, { Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/sites/{site}/attend'
      .replaceAll('{site}', site);

    // ignore: prefer_final_locals
    Object? postBody;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    const contentTypes = <String>[];


    return apiClient.invokeAPI(
      path,
      'POST',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// 立即签到
  ///
  /// Parameters:
  ///
  /// * [String] site (required):
  Future<AppSiteAttendance?> attendSite(String site, { Future<void>? abortTrigger, }) async {
    final response = await attendSiteWithHttpInfo(site, abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      return await apiClient.deserializeAsync(await _decodeBodyBytes(response), 'AppSiteAttendance',) as AppSiteAttendance;

    }
    return null;
  }

  /// 停止会话进行中的回答（没有时什么也不做）
  ///
  /// Note: This method returns the HTTP [Response].
  ///
  /// Parameters:
  ///
  /// * [int] id (required):
  Future<Response> cancelAssistantRunWithHttpInfo(int id, { Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/assistant/conversations/{id}/cancel'
      .replaceAll('{id}', id.toString());

    // ignore: prefer_final_locals
    Object? postBody;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    const contentTypes = <String>[];


    return apiClient.invokeAPI(
      path,
      'POST',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// 停止会话进行中的回答（没有时什么也不做）
  ///
  /// Parameters:
  ///
  /// * [int] id (required):
  Future<AppOK?> cancelAssistantRun(int id, { Future<void>? abortTrigger, }) async {
    final response = await cancelAssistantRunWithHttpInfo(id, abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      return await apiClient.deserializeAsync(await _decodeBodyBytes(response), 'AppOK',) as AppOK;

    }
    return null;
  }

  /// 取消一条在等的；已经不在等了回 409
  ///
  /// Note: This method returns the HTTP [Response].
  ///
  /// Parameters:
  ///
  /// * [int] id (required):
  ///
  /// * [AppFreeWatchCancel] appFreeWatchCancel:
  Future<Response> cancelFreeWatchWithHttpInfo(int id, { AppFreeWatchCancel? appFreeWatchCancel, Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/free-watches/{id}/cancel'
      .replaceAll('{id}', id.toString());

    // ignore: prefer_final_locals
    Object? postBody = appFreeWatchCancel;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    const contentTypes = <String>['application/json'];


    return apiClient.invokeAPI(
      path,
      'POST',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// 取消一条在等的；已经不在等了回 409
  ///
  /// Parameters:
  ///
  /// * [int] id (required):
  ///
  /// * [AppFreeWatchCancel] appFreeWatchCancel:
  Future<AppFreeWatch?> cancelFreeWatch(int id, { AppFreeWatchCancel? appFreeWatchCancel, Future<void>? abortTrigger, }) async {
    final response = await cancelFreeWatchWithHttpInfo(id, appFreeWatchCancel: appFreeWatchCancel, abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      return await apiClient.deserializeAsync(await _decodeBodyBytes(response), 'AppFreeWatch',) as AppFreeWatch;

    }
    return null;
  }

  /// 新建会话；带了 message 时接着发这一条（回 202 与这次运行）
  ///
  /// Note: This method returns the HTTP [Response].
  ///
  /// Parameters:
  ///
  /// * [AppAssistantCreate] appAssistantCreate (required):
  Future<Response> createAssistantConversationWithHttpInfo(AppAssistantCreate appAssistantCreate, { Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/assistant/conversations';

    // ignore: prefer_final_locals
    Object? postBody = appAssistantCreate;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    const contentTypes = <String>['application/json'];


    return apiClient.invokeAPI(
      path,
      'POST',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// 新建会话；带了 message 时接着发这一条（回 202 与这次运行）
  ///
  /// Parameters:
  ///
  /// * [AppAssistantCreate] appAssistantCreate (required):
  Future<AppAssistantCreateResult?> createAssistantConversation(AppAssistantCreate appAssistantCreate, { Future<void>? abortTrigger, }) async {
    final response = await createAssistantConversationWithHttpInfo(appAssistantCreate, abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      return await apiClient.deserializeAsync(await _decodeBodyBytes(response), 'AppAssistantCreateResult',) as AppAssistantCreateResult;

    }
    return null;
  }

  /// Performs an HTTP 'POST /brush/tasks' operation and returns the [Response].
  /// Parameters:
  ///
  /// * [AppBrushInput] appBrushInput (required):
  Future<Response> createBrushTaskWithHttpInfo(AppBrushInput appBrushInput, { Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/brush/tasks';

    // ignore: prefer_final_locals
    Object? postBody = appBrushInput;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    const contentTypes = <String>['application/json'];


    return apiClient.invokeAPI(
      path,
      'POST',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// Parameters:
  ///
  /// * [AppBrushInput] appBrushInput (required):
  Future<AppBrushConfig?> createBrushTask(AppBrushInput appBrushInput, { Future<void>? abortTrigger, }) async {
    final response = await createBrushTaskWithHttpInfo(appBrushInput, abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      return await apiClient.deserializeAsync(await _decodeBodyBytes(response), 'AppBrushConfig',) as AppBrushConfig;

    }
    return null;
  }

  /// 批量登记等免费（dry_run 只算不写）：只写记录，从不推送，免费了由后台检查照常过免费门禁与推送闸门再推
  ///
  /// Note: This method returns the HTTP [Response].
  ///
  /// Parameters:
  ///
  /// * [AppFreeWatchBatchRequest] appFreeWatchBatchRequest (required):
  Future<Response> createFreeWatchBatchWithHttpInfo(AppFreeWatchBatchRequest appFreeWatchBatchRequest, { Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/free-watches/batch';

    // ignore: prefer_final_locals
    Object? postBody = appFreeWatchBatchRequest;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    const contentTypes = <String>['application/json'];


    return apiClient.invokeAPI(
      path,
      'POST',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// 批量登记等免费（dry_run 只算不写）：只写记录，从不推送，免费了由后台检查照常过免费门禁与推送闸门再推
  ///
  /// Parameters:
  ///
  /// * [AppFreeWatchBatchRequest] appFreeWatchBatchRequest (required):
  Future<AppFreeWatchBatchResult?> createFreeWatchBatch(AppFreeWatchBatchRequest appFreeWatchBatchRequest, { Future<void>? abortTrigger, }) async {
    final response = await createFreeWatchBatchWithHttpInfo(appFreeWatchBatchRequest, abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      return await apiClient.deserializeAsync(await _decodeBodyBytes(response), 'AppFreeWatchBatchResult',) as AppFreeWatchBatchResult;

    }
    return null;
  }

  /// 新建订阅
  ///
  /// Note: This method returns the HTTP [Response].
  ///
  /// Parameters:
  ///
  /// * [AppSubscriptionCreate] appSubscriptionCreate (required):
  Future<Response> createSubscriptionWithHttpInfo(AppSubscriptionCreate appSubscriptionCreate, { Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/subscriptions';

    // ignore: prefer_final_locals
    Object? postBody = appSubscriptionCreate;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    const contentTypes = <String>['application/json'];


    return apiClient.invokeAPI(
      path,
      'POST',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// 新建订阅
  ///
  /// Parameters:
  ///
  /// * [AppSubscriptionCreate] appSubscriptionCreate (required):
  Future<AppSubscription?> createSubscription(AppSubscriptionCreate appSubscriptionCreate, { Future<void>? abortTrigger, }) async {
    final response = await createSubscriptionWithHttpInfo(appSubscriptionCreate, abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      return await apiClient.deserializeAsync(await _decodeBodyBytes(response), 'AppSubscription',) as AppSubscription;

    }
    return null;
  }

  /// 确认或拒绝一个待确认的改动类操作（要 app:write；已经有结论的回 409）
  ///
  /// Note: This method returns the HTTP [Response].
  ///
  /// Parameters:
  ///
  /// * [int] id (required):
  ///
  /// * [AppAssistantDecide] appAssistantDecide (required):
  Future<Response> decideAssistantConfirmationWithHttpInfo(int id, AppAssistantDecide appAssistantDecide, { Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/assistant/confirmations/{id}'
      .replaceAll('{id}', id.toString());

    // ignore: prefer_final_locals
    Object? postBody = appAssistantDecide;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    const contentTypes = <String>['application/json'];


    return apiClient.invokeAPI(
      path,
      'POST',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// 确认或拒绝一个待确认的改动类操作（要 app:write；已经有结论的回 409）
  ///
  /// Parameters:
  ///
  /// * [int] id (required):
  ///
  /// * [AppAssistantDecide] appAssistantDecide (required):
  Future<AppAssistantConfirmation?> decideAssistantConfirmation(int id, AppAssistantDecide appAssistantDecide, { Future<void>? abortTrigger, }) async {
    final response = await decideAssistantConfirmationWithHttpInfo(id, appAssistantDecide, abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      return await apiClient.deserializeAsync(await _decodeBodyBytes(response), 'AppAssistantConfirmation',) as AppAssistantConfirmation;

    }
    return null;
  }

  /// 删除会话连同消息与待确认记录（正在回答的回 409）
  ///
  /// Note: This method returns the HTTP [Response].
  ///
  /// Parameters:
  ///
  /// * [int] id (required):
  Future<Response> deleteAssistantConversationWithHttpInfo(int id, { Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/assistant/conversations/{id}'
      .replaceAll('{id}', id.toString());

    // ignore: prefer_final_locals
    Object? postBody;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    const contentTypes = <String>[];


    return apiClient.invokeAPI(
      path,
      'DELETE',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// 删除会话连同消息与待确认记录（正在回答的回 409）
  ///
  /// Parameters:
  ///
  /// * [int] id (required):
  Future<AppOK?> deleteAssistantConversation(int id, { Future<void>? abortTrigger, }) async {
    final response = await deleteAssistantConversationWithHttpInfo(id, abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      return await apiClient.deserializeAsync(await _decodeBodyBytes(response), 'AppOK',) as AppOK;

    }
    return null;
  }

  /// Performs an HTTP 'DELETE /brush/tasks/{id}' operation and returns the [Response].
  /// Parameters:
  ///
  /// * [int] id (required):
  Future<Response> deleteBrushTaskWithHttpInfo(int id, { Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/brush/tasks/{id}'
      .replaceAll('{id}', id.toString());

    // ignore: prefer_final_locals
    Object? postBody;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    const contentTypes = <String>[];


    return apiClient.invokeAPI(
      path,
      'DELETE',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// Parameters:
  ///
  /// * [int] id (required):
  Future<AppOK?> deleteBrushTask(int id, { Future<void>? abortTrigger, }) async {
    final response = await deleteBrushTaskWithHttpInfo(id, abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      return await apiClient.deserializeAsync(await _decodeBodyBytes(response), 'AppOK',) as AppOK;

    }
    return null;
  }

  /// 删掉一个制作组的集号规则
  ///
  /// Note: This method returns the HTTP [Response].
  ///
  /// Parameters:
  ///
  /// * [int] id (required):
  ///
  /// * [String] group:
  ///   制作组；不给是删对所有组的那条
  Future<Response> deleteEpisodeRuleWithHttpInfo(int id, { String? group, Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/subscriptions/{id}/episode-rules'
      .replaceAll('{id}', id.toString());

    // ignore: prefer_final_locals
    Object? postBody;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    if (group != null) {
      queryParams.addAll(_queryParams('', 'group', group));
    }

    const contentTypes = <String>[];


    return apiClient.invokeAPI(
      path,
      'DELETE',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// 删掉一个制作组的集号规则
  ///
  /// Parameters:
  ///
  /// * [int] id (required):
  ///
  /// * [String] group:
  ///   制作组；不给是删对所有组的那条
  Future<List<AppEpisodeRule>?> deleteEpisodeRule(int id, { String? group, Future<void>? abortTrigger, }) async {
    final response = await deleteEpisodeRuleWithHttpInfo(id, group: group, abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      final responseBody = await _decodeBodyBytes(response);
      return (await apiClient.deserializeAsync(responseBody, 'List<AppEpisodeRule>') as List)
        .cast<AppEpisodeRule>()
        .toList(growable: false);

    }
    return null;
  }

  /// 删除订阅（下载器里的种子与媒体库里的文件不动）
  ///
  /// Note: This method returns the HTTP [Response].
  ///
  /// Parameters:
  ///
  /// * [int] id (required):
  Future<Response> deleteSubscriptionWithHttpInfo(int id, { Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/subscriptions/{id}'
      .replaceAll('{id}', id.toString());

    // ignore: prefer_final_locals
    Object? postBody;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    const contentTypes = <String>[];


    return apiClient.invokeAPI(
      path,
      'DELETE',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// 删除订阅（下载器里的种子与媒体库里的文件不动）
  ///
  /// Parameters:
  ///
  /// * [int] id (required):
  Future<AppOK?> deleteSubscription(int id, { Future<void>? abortTrigger, }) async {
    final response = await deleteSubscriptionWithHttpInfo(id, abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      return await apiClient.deserializeAsync(await _decodeBodyBytes(response), 'AppOK',) as AppOK;

    }
    return null;
  }

  /// 探索：TMDB 的热门、流行与搜索
  ///
  /// Note: This method returns the HTTP [Response].
  ///
  /// Parameters:
  ///
  /// * [String] kind (required):
  ///
  /// * [String] list:
  ///
  /// * [String] q:
  ///
  /// * [int] page:
  Future<Response> exploreWithHttpInfo(String kind, { String? list, String? q, int? page, Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/explore';

    // ignore: prefer_final_locals
    Object? postBody;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

      queryParams.addAll(_queryParams('', 'kind', kind));
    if (list != null) {
      queryParams.addAll(_queryParams('', 'list', list));
    }
    if (q != null) {
      queryParams.addAll(_queryParams('', 'q', q));
    }
    if (page != null) {
      queryParams.addAll(_queryParams('', 'page', page));
    }

    const contentTypes = <String>[];


    return apiClient.invokeAPI(
      path,
      'GET',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// 探索：TMDB 的热门、流行与搜索
  ///
  /// Parameters:
  ///
  /// * [String] kind (required):
  ///
  /// * [String] list:
  ///
  /// * [String] q:
  ///
  /// * [int] page:
  Future<AppExplorePage?> explore(String kind, { String? list, String? q, int? page, Future<void>? abortTrigger, }) async {
    final response = await exploreWithHttpInfo(kind, list: list, q: q, page: page, abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      return await apiClient.deserializeAsync(await _decodeBodyBytes(response), 'AppExplorePage',) as AppExplorePage;

    }
    return null;
  }

  /// 一个会话：最近的消息、待确认操作与接着读事件的位置
  ///
  /// Note: This method returns the HTTP [Response].
  ///
  /// Parameters:
  ///
  /// * [int] id (required):
  Future<Response> getAssistantConversationWithHttpInfo(int id, { Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/assistant/conversations/{id}'
      .replaceAll('{id}', id.toString());

    // ignore: prefer_final_locals
    Object? postBody;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    const contentTypes = <String>[];


    return apiClient.invokeAPI(
      path,
      'GET',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// 一个会话：最近的消息、待确认操作与接着读事件的位置
  ///
  /// Parameters:
  ///
  /// * [int] id (required):
  Future<AppAssistantConversationDetail?> getAssistantConversation(int id, { Future<void>? abortTrigger, }) async {
    final response = await getAssistantConversationWithHttpInfo(id, abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      return await apiClient.deserializeAsync(await _decodeBodyBytes(response), 'AppAssistantConversationDetail',) as AppAssistantConversationDetail;

    }
    return null;
  }

  /// 长轮询会话的事件：after 以后有事件马上回，没有时最多等 wait 秒
  ///
  /// Note: This method returns the HTTP [Response].
  ///
  /// Parameters:
  ///
  /// * [int] id (required):
  ///
  /// * [int] after:
  ///   上次读到的序号（会话详情的 last_seq，或者上一页的 last）
  ///
  /// * [int] wait:
  ///   没有事件时最多等几秒，默认与上限都是 25
  Future<Response> getAssistantEventsWithHttpInfo(int id, { int? after, int? wait, Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/assistant/conversations/{id}/events'
      .replaceAll('{id}', id.toString());

    // ignore: prefer_final_locals
    Object? postBody;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    if (after != null) {
      queryParams.addAll(_queryParams('', 'after', after));
    }
    if (wait != null) {
      queryParams.addAll(_queryParams('', 'wait', wait));
    }

    const contentTypes = <String>[];


    return apiClient.invokeAPI(
      path,
      'GET',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// 长轮询会话的事件：after 以后有事件马上回，没有时最多等 wait 秒
  ///
  /// Parameters:
  ///
  /// * [int] id (required):
  ///
  /// * [int] after:
  ///   上次读到的序号（会话详情的 last_seq，或者上一页的 last）
  ///
  /// * [int] wait:
  ///   没有事件时最多等几秒，默认与上限都是 25
  Future<AppAssistantEventPage?> getAssistantEvents(int id, { int? after, int? wait, Future<void>? abortTrigger, }) async {
    final response = await getAssistantEventsWithHttpInfo(id, after: after, wait: wait, abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      return await apiClient.deserializeAsync(await _decodeBodyBytes(response), 'AppAssistantEventPage',) as AppAssistantEventPage;

    }
    return null;
  }

  /// AI 助手启用没有、用的模型、调用者能不能确认改动类操作（不含 Key 与接口地址）
  ///
  /// Note: This method returns the HTTP [Response].
  Future<Response> getAssistantStatusWithHttpInfo({ Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/assistant/status';

    // ignore: prefer_final_locals
    Object? postBody;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    const contentTypes = <String>[];


    return apiClient.invokeAPI(
      path,
      'GET',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// AI 助手启用没有、用的模型、调用者能不能确认改动类操作（不含 Key 与接口地址）
  Future<AppAssistantStatus?> getAssistantStatus({ Future<void>? abortTrigger, }) async {
    final response = await getAssistantStatusWithHttpInfo(abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      return await apiClient.deserializeAsync(await _decodeBodyBytes(response), 'AppAssistantStatus',) as AppAssistantStatus;

    }
    return null;
  }

  /// 刷流收益按日、周、月、季度或年分段
  ///
  /// 最近 periods 段全部刷流任务的合计与每个任务的收益（主机时区，周从周一开始）。 最后一段是当前这一段（今天、本周、本月、本季度、今年），只算到今天。 periods 默认 day 30、week 12、month 12、quarter 8、year 5，最多 366、104、60、40、20。 主机的 GET /meta 的 features 里有 brush_stats 时才提供这个接口。
  ///
  /// Note: This method returns the HTTP [Response].
  ///
  /// Parameters:
  ///
  /// * [String] granularity:
  ///
  /// * [int] periods:
  Future<Response> getBrushStatsWithHttpInfo({ String? granularity, int? periods, Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/brush/stats';

    // ignore: prefer_final_locals
    Object? postBody;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    if (granularity != null) {
      queryParams.addAll(_queryParams('', 'granularity', granularity));
    }
    if (periods != null) {
      queryParams.addAll(_queryParams('', 'periods', periods));
    }

    const contentTypes = <String>[];


    return apiClient.invokeAPI(
      path,
      'GET',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// 刷流收益按日、周、月、季度或年分段
  ///
  /// 最近 periods 段全部刷流任务的合计与每个任务的收益（主机时区，周从周一开始）。 最后一段是当前这一段（今天、本周、本月、本季度、今年），只算到今天。 periods 默认 day 30、week 12、month 12、quarter 8、year 5，最多 366、104、60、40、20。 主机的 GET /meta 的 features 里有 brush_stats 时才提供这个接口。
  ///
  /// Parameters:
  ///
  /// * [String] granularity:
  ///
  /// * [int] periods:
  Future<AppBrushStats?> getBrushStats({ String? granularity, int? periods, Future<void>? abortTrigger, }) async {
    final response = await getBrushStatsWithHttpInfo(granularity: granularity, periods: periods, abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      return await apiClient.deserializeAsync(await _decodeBodyBytes(response), 'AppBrushStats',) as AppBrushStats;

    }
    return null;
  }

  /// Performs an HTTP 'GET /brush/tasks/{id}' operation and returns the [Response].
  /// Parameters:
  ///
  /// * [int] id (required):
  Future<Response> getBrushTaskWithHttpInfo(int id, { Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/brush/tasks/{id}'
      .replaceAll('{id}', id.toString());

    // ignore: prefer_final_locals
    Object? postBody;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    const contentTypes = <String>[];


    return apiClient.invokeAPI(
      path,
      'GET',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// Parameters:
  ///
  /// * [int] id (required):
  Future<AppBrushConfig?> getBrushTask(int id, { Future<void>? abortTrigger, }) async {
    final response = await getBrushTaskWithHttpInfo(id, abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      return await apiClient.deserializeAsync(await _decodeBodyBytes(response), 'AppBrushConfig',) as AppBrushConfig;

    }
    return null;
  }

  /// 一类配置的现状（要 app:config 与 app:read）；密钥的值是 <已设置> 或空串
  ///
  /// Note: This method returns the HTTP [Response].
  ///
  /// Parameters:
  ///
  /// * [String] resource (required):
  ///   配置的名字，例如 global、downloaders、sites、rss（GET /config 列出全部）
  ///
  /// * [String] id:
  ///   列表类配置只看这一项（id_field 的值）
  Future<Response> getConfigWithHttpInfo(String resource, { String? id, Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/config/{resource}'
      .replaceAll('{resource}', resource);

    // ignore: prefer_final_locals
    Object? postBody;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    if (id != null) {
      queryParams.addAll(_queryParams('', 'id', id));
    }

    const contentTypes = <String>[];


    return apiClient.invokeAPI(
      path,
      'GET',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// 一类配置的现状（要 app:config 与 app:read）；密钥的值是 <已设置> 或空串
  ///
  /// Parameters:
  ///
  /// * [String] resource (required):
  ///   配置的名字，例如 global、downloaders、sites、rss（GET /config 列出全部）
  ///
  /// * [String] id:
  ///   列表类配置只看这一项（id_field 的值）
  Future<AppConfigState?> getConfig(String resource, { String? id, Future<void>? abortTrigger, }) async {
    final response = await getConfigWithHttpInfo(resource, id: id, abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      return await apiClient.deserializeAsync(await _decodeBodyBytes(response), 'AppConfigState',) as AppConfigState;

    }
    return null;
  }

  /// 配置目录（要 app:config 与 app:read）：能经接口读改的各类配置、能做的操作、能改的字段与密钥字段
  ///
  /// Note: This method returns the HTTP [Response].
  Future<Response> getConfigCatalogWithHttpInfo({ Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/config';

    // ignore: prefer_final_locals
    Object? postBody;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    const contentTypes = <String>[];


    return apiClient.invokeAPI(
      path,
      'GET',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// 配置目录（要 app:config 与 app:read）：能经接口读改的各类配置、能做的操作、能改的字段与密钥字段
  Future<AppConfigCatalog?> getConfigCatalog({ Future<void>? abortTrigger, }) async {
    final response = await getConfigCatalogWithHttpInfo(abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      return await apiClient.deserializeAsync(await _decodeBodyBytes(response), 'AppConfigCatalog',) as AppConfigCatalog;

    }
    return null;
  }

  /// 一台下载器现有的分类与标签（推送时选）
  ///
  /// 读这台下载器的种子列表，汇总种子上用到的分类与标签；qBittorrent 里建好、没有种子用的分类也列出。 Transmission 没有分类（推送时给的分类会写成第一个 label）：supports_category 为假、categories 是空的， labels 都在 tags 里。下载器不存在或没有启用时回 404，取不到实例或读不到种子列表时回 502（upstream）， 15 秒内没有读完时回 504（timeout）。主机的 GET /meta 的 features 里有 downloader_labels 时才提供这个接口。
  ///
  /// Note: This method returns the HTTP [Response].
  ///
  /// Parameters:
  ///
  /// * [int] id (required):
  ///   下载器的编号（GET /downloaders 的 id）
  Future<Response> getDownloaderLabelsWithHttpInfo(int id, { Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/downloaders/{id}/labels'
      .replaceAll('{id}', id.toString());

    // ignore: prefer_final_locals
    Object? postBody;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    const contentTypes = <String>[];


    return apiClient.invokeAPI(
      path,
      'GET',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// 一台下载器现有的分类与标签（推送时选）
  ///
  /// 读这台下载器的种子列表，汇总种子上用到的分类与标签；qBittorrent 里建好、没有种子用的分类也列出。 Transmission 没有分类（推送时给的分类会写成第一个 label）：supports_category 为假、categories 是空的， labels 都在 tags 里。下载器不存在或没有启用时回 404，取不到实例或读不到种子列表时回 502（upstream）， 15 秒内没有读完时回 504（timeout）。主机的 GET /meta 的 features 里有 downloader_labels 时才提供这个接口。
  ///
  /// Parameters:
  ///
  /// * [int] id (required):
  ///   下载器的编号（GET /downloaders 的 id）
  Future<AppDownloaderLabels?> getDownloaderLabels(int id, { Future<void>? abortTrigger, }) async {
    final response = await getDownloaderLabelsWithHttpInfo(id, abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      return await apiClient.deserializeAsync(await _decodeBodyBytes(response), 'AppDownloaderLabels',) as AppDownloaderLabels;

    }
    return null;
  }

  /// 站点图标（图片）
  ///
  /// Note: This method returns the HTTP [Response].
  ///
  /// Parameters:
  ///
  /// * [String] site (required):
  Future<Response> getFaviconWithHttpInfo(String site, { Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/favicon/{site}'
      .replaceAll('{site}', site);

    // ignore: prefer_final_locals
    Object? postBody;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    const contentTypes = <String>[];


    return apiClient.invokeAPI(
      path,
      'GET',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// 站点图标（图片）
  ///
  /// Parameters:
  ///
  /// * [String] site (required):
  Future<MultipartFile?> getFavicon(String site, { Future<void>? abortTrigger, }) async {
    final response = await getFaviconWithHttpInfo(site, abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      return await apiClient.deserializeAsync(await _decodeBodyBytes(response), 'MultipartFile',) as MultipartFile;

    }
    return null;
  }

  /// 版本、兼容级别、功能组与调用者自己的权限
  ///
  /// Note: This method returns the HTTP [Response].
  Future<Response> getMetaWithHttpInfo({ Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/meta';

    // ignore: prefer_final_locals
    Object? postBody;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    const contentTypes = <String>[];


    return apiClient.invokeAPI(
      path,
      'GET',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// 版本、兼容级别、功能组与调用者自己的权限
  Future<AppMeta?> getMeta({ Future<void>? abortTrigger, }) async {
    final response = await getMetaWithHttpInfo(abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      return await apiClient.deserializeAsync(await _decodeBodyBytes(response), 'AppMeta',) as AppMeta;

    }
    return null;
  }

  /// Performs an HTTP 'GET /mobile/options' operation and returns the [Response].
  Future<Response> getMobileOptionsWithHttpInfo({ Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/mobile/options';

    // ignore: prefer_final_locals
    Object? postBody;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    const contentTypes = <String>[];


    return apiClient.invokeAPI(
      path,
      'GET',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  Future<AppMobileOptions?> getMobileOptions({ Future<void>? abortTrigger, }) async {
    final response = await getMobileOptionsWithHttpInfo(abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      return await apiClient.deserializeAsync(await _decodeBodyBytes(response), 'AppMobileOptions',) as AppMobileOptions;

    }
    return null;
  }

  /// 已启用站点的合计与今天的增量
  ///
  /// Note: This method returns the HTTP [Response].
  Future<Response> getOverviewWithHttpInfo({ Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/overview';

    // ignore: prefer_final_locals
    Object? postBody;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    const contentTypes = <String>[];


    return apiClient.invokeAPI(
      path,
      'GET',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// 已启用站点的合计与今天的增量
  Future<AppOverview?> getOverview({ Future<void>? abortTrigger, }) async {
    final response = await getOverviewWithHttpInfo(abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      return await apiClient.deserializeAsync(await _decodeBodyBytes(response), 'AppOverview',) as AppOverview;

    }
    return null;
  }

  /// 分享率保护：各站点的状态（已触发的在前）；`/meta` 的 features 含 ratio_guard 时才有
  ///
  /// Note: This method returns the HTTP [Response].
  Future<Response> getRatioGuardWithHttpInfo({ Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/guard';

    // ignore: prefer_final_locals
    Object? postBody;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    const contentTypes = <String>[];


    return apiClient.invokeAPI(
      path,
      'GET',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// 分享率保护：各站点的状态（已触发的在前）；`/meta` 的 features 含 ratio_guard 时才有
  Future<AppGuardStatus?> getRatioGuard({ Future<void>? abortTrigger, }) async {
    final response = await getRatioGuardWithHttpInfo(abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      return await apiClient.deserializeAsync(await _decodeBodyBytes(response), 'AppGuardStatus',) as AppGuardStatus;

    }
    return null;
  }

  /// Performs an HTTP 'GET /stats/aggregated' operation and returns the [Response].
  Future<Response> getStatsAggregatedWithHttpInfo({ Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/stats/aggregated';

    // ignore: prefer_final_locals
    Object? postBody;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    const contentTypes = <String>[];


    return apiClient.invokeAPI(
      path,
      'GET',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  Future<AppStatsAggregated?> getStatsAggregated({ Future<void>? abortTrigger, }) async {
    final response = await getStatsAggregatedWithHttpInfo(abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      return await apiClient.deserializeAsync(await _decodeBodyBytes(response), 'AppStatsAggregated',) as AppStatsAggregated;

    }
    return null;
  }

  /// Performs an HTTP 'GET /stats/summary' operation and returns the [Response].
  /// Parameters:
  ///
  /// * [String] range:
  Future<Response> getStatsSummaryWithHttpInfo({ String? range, Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/stats/summary';

    // ignore: prefer_final_locals
    Object? postBody;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    if (range != null) {
      queryParams.addAll(_queryParams('', 'range', range));
    }

    const contentTypes = <String>[];


    return apiClient.invokeAPI(
      path,
      'GET',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// Parameters:
  ///
  /// * [String] range:
  Future<AppStatsSummary?> getStatsSummary({ String? range, Future<void>? abortTrigger, }) async {
    final response = await getStatsSummaryWithHttpInfo(range: range, abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      return await apiClient.deserializeAsync(await _decodeBodyBytes(response), 'AppStatsSummary',) as AppStatsSummary;

    }
    return null;
  }

  /// 订阅详情：每一集与下载过的种子
  ///
  /// Note: This method returns the HTTP [Response].
  ///
  /// Parameters:
  ///
  /// * [int] id (required):
  Future<Response> getSubscriptionWithHttpInfo(int id, { Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/subscriptions/{id}'
      .replaceAll('{id}', id.toString());

    // ignore: prefer_final_locals
    Object? postBody;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    const contentTypes = <String>[];


    return apiClient.invokeAPI(
      path,
      'GET',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// 订阅详情：每一集与下载过的种子
  ///
  /// Parameters:
  ///
  /// * [int] id (required):
  Future<AppSubscriptionDetail?> getSubscription(int id, { Future<void>? abortTrigger, }) async {
    final response = await getSubscriptionWithHttpInfo(id, abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      return await apiClient.deserializeAsync(await _decodeBodyBytes(response), 'AppSubscriptionDetail',) as AppSubscriptionDetail;

    }
    return null;
  }

  /// 新建订阅前读条目（只读）：名字、年份、一共几季与这一季几集、是不是动画、「自动」会整理进哪个库、这一季是不是已经在追
  ///
  /// Note: This method returns the HTTP [Response].
  ///
  /// Parameters:
  ///
  /// * [String] mediaType (required):
  ///
  /// * [int] tmdbId (required):
  ///
  /// * [int] season:
  ///   剧集的季，不带或 0 是最新一季；电影不用
  Future<Response> getSubscriptionDraftWithHttpInfo(String mediaType, int tmdbId, { int? season, Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/subscriptions/draft';

    // ignore: prefer_final_locals
    Object? postBody;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

      queryParams.addAll(_queryParams('', 'media_type', mediaType));
      queryParams.addAll(_queryParams('', 'tmdb_id', tmdbId));
    if (season != null) {
      queryParams.addAll(_queryParams('', 'season', season));
    }

    const contentTypes = <String>[];


    return apiClient.invokeAPI(
      path,
      'GET',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// 新建订阅前读条目（只读）：名字、年份、一共几季与这一季几集、是不是动画、「自动」会整理进哪个库、这一季是不是已经在追
  ///
  /// Parameters:
  ///
  /// * [String] mediaType (required):
  ///
  /// * [int] tmdbId (required):
  ///
  /// * [int] season:
  ///   剧集的季，不带或 0 是最新一季；电影不用
  Future<AppSubscriptionDraft?> getSubscriptionDraft(String mediaType, int tmdbId, { int? season, Future<void>? abortTrigger, }) async {
    final response = await getSubscriptionDraftWithHttpInfo(mediaType, tmdbId, season: season, abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      return await apiClient.deserializeAsync(await _decodeBodyBytes(response), 'AppSubscriptionDraft',) as AppSubscriptionDraft;

    }
    return null;
  }

  /// TMDB 图片（海报等），由 pt-tools 按自己的 TMDB 图片地址与代理去取
  ///
  /// Note: This method returns the HTTP [Response].
  ///
  /// Parameters:
  ///
  /// * [String] size (required):
  ///   海报尺寸（不提供原图）
  ///
  /// * [String] file (required):
  ///   poster_path 去掉开头的 /
  Future<Response> getTmdbImageWithHttpInfo(String size, String file, { Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/images/tmdb/{size}/{file}'
      .replaceAll('{size}', size)
      .replaceAll('{file}', file);

    // ignore: prefer_final_locals
    Object? postBody;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    const contentTypes = <String>[];


    return apiClient.invokeAPI(
      path,
      'GET',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// TMDB 图片（海报等），由 pt-tools 按自己的 TMDB 图片地址与代理去取
  ///
  /// Parameters:
  ///
  /// * [String] size (required):
  ///   海报尺寸（不提供原图）
  ///
  /// * [String] file (required):
  ///   poster_path 去掉开头的 /
  Future<MultipartFile?> getTmdbImage(String size, String file, { Future<void>? abortTrigger, }) async {
    final response = await getTmdbImageWithHttpInfo(size, file, abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      return await apiClient.deserializeAsync(await _decodeBodyBytes(response), 'MultipartFile',) as MultipartFile;

    }
    return null;
  }

  /// 有没有新版本
  ///
  /// Note: This method returns the HTTP [Response].
  ///
  /// Parameters:
  ///
  /// * [String] includePrerelease:
  Future<Response> getUpdatesWithHttpInfo({ String? includePrerelease, Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/updates';

    // ignore: prefer_final_locals
    Object? postBody;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    if (includePrerelease != null) {
      queryParams.addAll(_queryParams('', 'include_prerelease', includePrerelease));
    }

    const contentTypes = <String>[];


    return apiClient.invokeAPI(
      path,
      'GET',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// 有没有新版本
  ///
  /// Parameters:
  ///
  /// * [String] includePrerelease:
  Future<AppUpdates?> getUpdates({ String? includePrerelease, Future<void>? abortTrigger, }) async {
    final response = await getUpdatesWithHttpInfo(includePrerelease: includePrerelease, abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      return await apiClient.deserializeAsync(await _decodeBodyBytes(response), 'AppUpdates',) as AppUpdates;

    }
    return null;
  }

  /// 调用者自己的 AI 助手会话（最近的在前，最多 100 个）
  ///
  /// Note: This method returns the HTTP [Response].
  Future<Response> listAssistantConversationsWithHttpInfo({ Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/assistant/conversations';

    // ignore: prefer_final_locals
    Object? postBody;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    const contentTypes = <String>[];


    return apiClient.invokeAPI(
      path,
      'GET',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// 调用者自己的 AI 助手会话（最近的在前，最多 100 个）
  Future<List<AppAssistantConversation>?> listAssistantConversations({ Future<void>? abortTrigger, }) async {
    final response = await listAssistantConversationsWithHttpInfo(abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      final responseBody = await _decodeBodyBytes(response);
      return (await apiClient.deserializeAsync(responseBody, 'List<AppAssistantConversation>') as List)
        .cast<AppAssistantConversation>()
        .toList(growable: false);

    }
    return null;
  }

  /// Performs an HTTP 'GET /brush/tasks/{id}/runs' operation and returns the [Response].
  /// Parameters:
  ///
  /// * [int] id (required):
  ///
  /// * [int] limit:
  ///
  /// * [int] offset:
  Future<Response> listBrushTaskRunsWithHttpInfo(int id, { int? limit, int? offset, Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/brush/tasks/{id}/runs'
      .replaceAll('{id}', id.toString());

    // ignore: prefer_final_locals
    Object? postBody;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    if (limit != null) {
      queryParams.addAll(_queryParams('', 'limit', limit));
    }
    if (offset != null) {
      queryParams.addAll(_queryParams('', 'offset', offset));
    }

    const contentTypes = <String>[];


    return apiClient.invokeAPI(
      path,
      'GET',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// Parameters:
  ///
  /// * [int] id (required):
  ///
  /// * [int] limit:
  ///
  /// * [int] offset:
  Future<AppBrushRunPage?> listBrushTaskRuns(int id, { int? limit, int? offset, Future<void>? abortTrigger, }) async {
    final response = await listBrushTaskRunsWithHttpInfo(id, limit: limit, offset: offset, abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      return await apiClient.deserializeAsync(await _decodeBodyBytes(response), 'AppBrushRunPage',) as AppBrushRunPage;

    }
    return null;
  }

  /// 刷流任务
  ///
  /// Note: This method returns the HTTP [Response].
  Future<Response> listBrushTasksWithHttpInfo({ Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/brush/tasks';

    // ignore: prefer_final_locals
    Object? postBody;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    const contentTypes = <String>[];


    return apiClient.invokeAPI(
      path,
      'GET',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// 刷流任务
  Future<List<AppBrushTask>?> listBrushTasks({ Future<void>? abortTrigger, }) async {
    final response = await listBrushTasksWithHttpInfo(abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      final responseBody = await _decodeBodyBytes(response);
      return (await apiClient.deserializeAsync(responseBody, 'List<AppBrushTask>') as List)
        .cast<AppBrushTask>()
        .toList(growable: false);

    }
    return null;
  }

  /// 每台启用的下载器正在做种的个数与体积
  ///
  /// 读各台下载器的种子列表：状态是做种的种子算做种，下载完了但暂停、停止、排队、校验中或出错的另外计数， 没下载完的不算。体积按种子大小相加，辅种和原种子各算一次（和站点上报的做种体积口径一样）， 所以合计比硬盘上实际占用的多。连不上的那台照样列出，reachable 为假、error 写明原因，不计入合计。 主机的 GET /meta 的 features 里有 downloader_seeding 时才提供这个接口。
  ///
  /// Note: This method returns the HTTP [Response].
  Future<Response> listDownloaderSeedingWithHttpInfo({ Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/downloaders/seeding';

    // ignore: prefer_final_locals
    Object? postBody;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    const contentTypes = <String>[];


    return apiClient.invokeAPI(
      path,
      'GET',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// 每台启用的下载器正在做种的个数与体积
  ///
  /// 读各台下载器的种子列表：状态是做种的种子算做种，下载完了但暂停、停止、排队、校验中或出错的另外计数， 没下载完的不算。体积按种子大小相加，辅种和原种子各算一次（和站点上报的做种体积口径一样）， 所以合计比硬盘上实际占用的多。连不上的那台照样列出，reachable 为假、error 写明原因，不计入合计。 主机的 GET /meta 的 features 里有 downloader_seeding 时才提供这个接口。
  Future<AppDownloaderSeedingList?> listDownloaderSeeding({ Future<void>? abortTrigger, }) async {
    final response = await listDownloaderSeedingWithHttpInfo(abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      return await apiClient.deserializeAsync(await _decodeBodyBytes(response), 'AppDownloaderSeedingList',) as AppDownloaderSeedingList;

    }
    return null;
  }

  /// 启用的下载器与它们现在的速度、剩余空间
  ///
  /// Note: This method returns the HTTP [Response].
  Future<Response> listDownloadersWithHttpInfo({ Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/downloaders';

    // ignore: prefer_final_locals
    Object? postBody;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    const contentTypes = <String>[];


    return apiClient.invokeAPI(
      path,
      'GET',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// 启用的下载器与它们现在的速度、剩余空间
  Future<AppDownloaderList?> listDownloaders({ Future<void>? abortTrigger, }) async {
    final response = await listDownloadersWithHttpInfo(abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      return await apiClient.deserializeAsync(await _decodeBodyBytes(response), 'AppDownloaderList',) as AppDownloaderList;

    }
    return null;
  }

  /// 追剧的集号规则（每个制作组一条；组为空的对所有组）
  ///
  /// Note: This method returns the HTTP [Response].
  ///
  /// Parameters:
  ///
  /// * [int] id (required):
  Future<Response> listEpisodeRulesWithHttpInfo(int id, { Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/subscriptions/{id}/episode-rules'
      .replaceAll('{id}', id.toString());

    // ignore: prefer_final_locals
    Object? postBody;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    const contentTypes = <String>[];


    return apiClient.invokeAPI(
      path,
      'GET',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// 追剧的集号规则（每个制作组一条；组为空的对所有组）
  ///
  /// Parameters:
  ///
  /// * [int] id (required):
  Future<List<AppEpisodeRule>?> listEpisodeRules(int id, { Future<void>? abortTrigger, }) async {
    final response = await listEpisodeRulesWithHttpInfo(id, abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      final responseBody = await _decodeBodyBytes(response);
      return (await apiClient.deserializeAsync(responseBody, 'List<AppEpisodeRule>') as List)
        .cast<AppEpisodeRule>()
        .toList(growable: false);

    }
    return null;
  }

  /// 等免费的记录（新建的在前）与各状态的条数；`/meta` 的 features 含 free_watch 时才有
  ///
  /// Note: This method returns the HTTP [Response].
  ///
  /// Parameters:
  ///
  /// * [String] status:
  ///
  /// * [String] source_:
  ///   登记来源：manual 网页单条（含以前没有来源的记录）、batch 网页多选、app App API、search 搜索订阅
  ///
  /// * [String] site:
  ///   站点（不分大小写）
  ///
  /// * [String] torrentId:
  ///
  /// * [String] q:
  ///
  /// * [int] page:
  ///
  /// * [int] pageSize:
  Future<Response> listFreeWatchesWithHttpInfo({ String? status, String? source_, String? site, String? torrentId, String? q, int? page, int? pageSize, Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/free-watches';

    // ignore: prefer_final_locals
    Object? postBody;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    if (status != null) {
      queryParams.addAll(_queryParams('', 'status', status));
    }
    if (source_ != null) {
      queryParams.addAll(_queryParams('', 'source', source_));
    }
    if (site != null) {
      queryParams.addAll(_queryParams('', 'site', site));
    }
    if (torrentId != null) {
      queryParams.addAll(_queryParams('', 'torrent_id', torrentId));
    }
    if (q != null) {
      queryParams.addAll(_queryParams('', 'q', q));
    }
    if (page != null) {
      queryParams.addAll(_queryParams('', 'page', page));
    }
    if (pageSize != null) {
      queryParams.addAll(_queryParams('', 'page_size', pageSize));
    }

    const contentTypes = <String>[];


    return apiClient.invokeAPI(
      path,
      'GET',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// 等免费的记录（新建的在前）与各状态的条数；`/meta` 的 features 含 free_watch 时才有
  ///
  /// Parameters:
  ///
  /// * [String] status:
  ///
  /// * [String] source_:
  ///   登记来源：manual 网页单条（含以前没有来源的记录）、batch 网页多选、app App API、search 搜索订阅
  ///
  /// * [String] site:
  ///   站点（不分大小写）
  ///
  /// * [String] torrentId:
  ///
  /// * [String] q:
  ///
  /// * [int] page:
  ///
  /// * [int] pageSize:
  Future<AppFreeWatchPage?> listFreeWatches({ String? status, String? source_, String? site, String? torrentId, String? q, int? page, int? pageSize, Future<void>? abortTrigger, }) async {
    final response = await listFreeWatchesWithHttpInfo(status: status, source_: source_, site: site, torrentId: torrentId, q: q, page: page, pageSize: pageSize, abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      return await apiClient.deserializeAsync(await _decodeBodyBytes(response), 'AppFreeWatchPage',) as AppFreeWatchPage;

    }
    return null;
  }

  /// 整理历史
  ///
  /// Note: This method returns the HTTP [Response].
  ///
  /// Parameters:
  ///
  /// * [String] status:
  ///
  /// * [String] q:
  ///
  /// * [int] page:
  ///
  /// * [int] pageSize:
  Future<Response> listMediaHistoryWithHttpInfo({ String? status, String? q, int? page, int? pageSize, Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/media/history';

    // ignore: prefer_final_locals
    Object? postBody;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    if (status != null) {
      queryParams.addAll(_queryParams('', 'status', status));
    }
    if (q != null) {
      queryParams.addAll(_queryParams('', 'q', q));
    }
    if (page != null) {
      queryParams.addAll(_queryParams('', 'page', page));
    }
    if (pageSize != null) {
      queryParams.addAll(_queryParams('', 'page_size', pageSize));
    }

    const contentTypes = <String>[];


    return apiClient.invokeAPI(
      path,
      'GET',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// 整理历史
  ///
  /// Parameters:
  ///
  /// * [String] status:
  ///
  /// * [String] q:
  ///
  /// * [int] page:
  ///
  /// * [int] pageSize:
  Future<AppMediaHistoryPage?> listMediaHistory({ String? status, String? q, int? page, int? pageSize, Future<void>? abortTrigger, }) async {
    final response = await listMediaHistoryWithHttpInfo(status: status, q: q, page: page, pageSize: pageSize, abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      return await apiClient.deserializeAsync(await _decodeBodyBytes(response), 'AppMediaHistoryPage',) as AppMediaHistoryPage;

    }
    return null;
  }

  /// 媒体库列表
  ///
  /// Note: This method returns the HTTP [Response].
  Future<Response> listMediaLibrariesWithHttpInfo({ Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/media/libraries';

    // ignore: prefer_final_locals
    Object? postBody;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    const contentTypes = <String>[];


    return apiClient.invokeAPI(
      path,
      'GET',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// 媒体库列表
  Future<List<AppMediaLibrary>?> listMediaLibraries({ Future<void>? abortTrigger, }) async {
    final response = await listMediaLibrariesWithHttpInfo(abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      final responseBody = await _decodeBodyBytes(response);
      return (await apiClient.deserializeAsync(responseBody, 'List<AppMediaLibrary>') as List)
        .cast<AppMediaLibrary>()
        .toList(growable: false);

    }
    return null;
  }

  /// 一个媒体库里整理好的内容：电影一部一项、剧集一季一项（导入的已有文件也算），最近入库的在前；`/meta` 的 features 含 media_library 时才有
  ///
  /// Note: This method returns the HTTP [Response].
  ///
  /// Parameters:
  ///
  /// * [int] id (required):
  ///   媒体库的编号（GET /media/libraries 的 id）；停用的库也能看
  ///
  /// * [String] q:
  ///   按整理时记下的片名搜索（最多 200 字节）：这一项里有一条记录的片名含它就列出（文件数、大小、集号仍按整项算）；只在显示时由 TMDB 补上的片名不参与搜索
  ///
  /// * [int] page:
  ///
  /// * [int] pageSize:
  Future<Response> listMediaLibraryItemsWithHttpInfo(int id, { String? q, int? page, int? pageSize, Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/media/libraries/{id}/items'
      .replaceAll('{id}', id.toString());

    // ignore: prefer_final_locals
    Object? postBody;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    if (q != null) {
      queryParams.addAll(_queryParams('', 'q', q));
    }
    if (page != null) {
      queryParams.addAll(_queryParams('', 'page', page));
    }
    if (pageSize != null) {
      queryParams.addAll(_queryParams('', 'page_size', pageSize));
    }

    const contentTypes = <String>[];


    return apiClient.invokeAPI(
      path,
      'GET',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// 一个媒体库里整理好的内容：电影一部一项、剧集一季一项（导入的已有文件也算），最近入库的在前；`/meta` 的 features 含 media_library 时才有
  ///
  /// Parameters:
  ///
  /// * [int] id (required):
  ///   媒体库的编号（GET /media/libraries 的 id）；停用的库也能看
  ///
  /// * [String] q:
  ///   按整理时记下的片名搜索（最多 200 字节）：这一项里有一条记录的片名含它就列出（文件数、大小、集号仍按整项算）；只在显示时由 TMDB 补上的片名不参与搜索
  ///
  /// * [int] page:
  ///
  /// * [int] pageSize:
  Future<AppMediaLibraryItemPage?> listMediaLibraryItems(int id, { String? q, int? page, int? pageSize, Future<void>? abortTrigger, }) async {
    final response = await listMediaLibraryItemsWithHttpInfo(id, q: q, page: page, pageSize: pageSize, abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      return await apiClient.deserializeAsync(await _decodeBodyBytes(response), 'AppMediaLibraryItemPage',) as AppMediaLibraryItemPage;

    }
    return null;
  }

  /// 站点、登录状态、今天的签到与站点上的用户数据
  ///
  /// Note: This method returns the HTTP [Response].
  Future<Response> listSitesWithHttpInfo({ Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/sites';

    // ignore: prefer_final_locals
    Object? postBody;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    const contentTypes = <String>[];


    return apiClient.invokeAPI(
      path,
      'GET',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// 站点、登录状态、今天的签到与站点上的用户数据
  Future<AppSiteList?> listSites({ Future<void>? abortTrigger, }) async {
    final response = await listSitesWithHttpInfo(abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      return await apiClient.deserializeAsync(await _decodeBodyBytes(response), 'AppSiteList',) as AppSiteList;

    }
    return null;
  }

  /// 追剧每一集的情况（电影没有分集，回 400）
  ///
  /// Note: This method returns the HTTP [Response].
  ///
  /// Parameters:
  ///
  /// * [int] id (required):
  Future<Response> listSubscriptionEpisodesWithHttpInfo(int id, { Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/subscriptions/{id}/episodes'
      .replaceAll('{id}', id.toString());

    // ignore: prefer_final_locals
    Object? postBody;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    const contentTypes = <String>[];


    return apiClient.invokeAPI(
      path,
      'GET',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// 追剧每一集的情况（电影没有分集，回 400）
  ///
  /// Parameters:
  ///
  /// * [int] id (required):
  Future<List<AppEpisode>?> listSubscriptionEpisodes(int id, { Future<void>? abortTrigger, }) async {
    final response = await listSubscriptionEpisodesWithHttpInfo(id, abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      final responseBody = await _decodeBodyBytes(response);
      return (await apiClient.deserializeAsync(responseBody, 'List<AppEpisode>') as List)
        .cast<AppEpisode>()
        .toList(growable: false);

    }
    return null;
  }

  /// 订阅的运行记录（新的在前）：每次搜索找到了什么、为什么没要、推送了哪个
  ///
  /// Note: This method returns the HTTP [Response].
  ///
  /// Parameters:
  ///
  /// * [int] id (required):
  ///
  /// * [int] page:
  ///
  /// * [int] pageSize:
  Future<Response> listSubscriptionRunsWithHttpInfo(int id, { int? page, int? pageSize, Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/subscriptions/{id}/runs'
      .replaceAll('{id}', id.toString());

    // ignore: prefer_final_locals
    Object? postBody;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    if (page != null) {
      queryParams.addAll(_queryParams('', 'page', page));
    }
    if (pageSize != null) {
      queryParams.addAll(_queryParams('', 'page_size', pageSize));
    }

    const contentTypes = <String>[];


    return apiClient.invokeAPI(
      path,
      'GET',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// 订阅的运行记录（新的在前）：每次搜索找到了什么、为什么没要、推送了哪个
  ///
  /// Parameters:
  ///
  /// * [int] id (required):
  ///
  /// * [int] page:
  ///
  /// * [int] pageSize:
  Future<AppSubscriptionRunPage?> listSubscriptionRuns(int id, { int? page, int? pageSize, Future<void>? abortTrigger, }) async {
    final response = await listSubscriptionRunsWithHttpInfo(id, page: page, pageSize: pageSize, abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      return await apiClient.deserializeAsync(await _decodeBodyBytes(response), 'AppSubscriptionRunPage',) as AppSubscriptionRunPage;

    }
    return null;
  }

  /// 订阅列表
  ///
  /// Note: This method returns the HTTP [Response].
  ///
  /// Parameters:
  ///
  /// * [String] status:
  ///
  /// * [String] q:
  Future<Response> listSubscriptionsWithHttpInfo({ String? status, String? q, Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/subscriptions';

    // ignore: prefer_final_locals
    Object? postBody;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    if (status != null) {
      queryParams.addAll(_queryParams('', 'status', status));
    }
    if (q != null) {
      queryParams.addAll(_queryParams('', 'q', q));
    }

    const contentTypes = <String>[];


    return apiClient.invokeAPI(
      path,
      'GET',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// 订阅列表
  ///
  /// Parameters:
  ///
  /// * [String] status:
  ///
  /// * [String] q:
  Future<List<AppSubscription>?> listSubscriptions({ String? status, String? q, Future<void>? abortTrigger, }) async {
    final response = await listSubscriptionsWithHttpInfo(status: status, q: q, abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      final responseBody = await _decodeBodyBytes(response);
      return (await apiClient.deserializeAsync(responseBody, 'List<AppSubscription>') as List)
        .cast<AppSubscription>()
        .toList(growable: false);

    }
    return null;
  }

  /// 任务列表（推送记录）
  ///
  /// Note: This method returns the HTTP [Response].
  ///
  /// Parameters:
  ///
  /// * [String] site:
  ///
  /// * [String] q:
  ///
  /// * [String] pushed:
  ///
  /// * [int] page:
  ///
  /// * [int] pageSize:
  Future<Response> listTasksWithHttpInfo({ String? site, String? q, String? pushed, int? page, int? pageSize, Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/tasks';

    // ignore: prefer_final_locals
    Object? postBody;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    if (site != null) {
      queryParams.addAll(_queryParams('', 'site', site));
    }
    if (q != null) {
      queryParams.addAll(_queryParams('', 'q', q));
    }
    if (pushed != null) {
      queryParams.addAll(_queryParams('', 'pushed', pushed));
    }
    if (page != null) {
      queryParams.addAll(_queryParams('', 'page', page));
    }
    if (pageSize != null) {
      queryParams.addAll(_queryParams('', 'page_size', pageSize));
    }

    const contentTypes = <String>[];


    return apiClient.invokeAPI(
      path,
      'GET',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// 任务列表（推送记录）
  ///
  /// Parameters:
  ///
  /// * [String] site:
  ///
  /// * [String] q:
  ///
  /// * [String] pushed:
  ///
  /// * [int] page:
  ///
  /// * [int] pageSize:
  Future<AppTaskPage?> listTasks({ String? site, String? q, String? pushed, int? page, int? pageSize, Future<void>? abortTrigger, }) async {
    final response = await listTasksWithHttpInfo(site: site, q: q, pushed: pushed, page: page, pageSize: pageSize, abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      return await apiClient.deserializeAsync(await _decodeBodyBytes(response), 'AppTaskPage',) as AppTaskPage;

    }
    return null;
  }

  /// 消息模板：事件的组、公共变量与各事件的变量、内置文字的样子与现在的模板
  ///
  /// Note: This method returns the HTTP [Response].
  Future<Response> listTemplatesWithHttpInfo({ Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/templates';

    // ignore: prefer_final_locals
    Object? postBody;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    const contentTypes = <String>[];


    return apiClient.invokeAPI(
      path,
      'GET',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// 消息模板：事件的组、公共变量与各事件的变量、内置文字的样子与现在的模板
  Future<AppTemplateCatalog?> listTemplates({ Future<void>? abortTrigger, }) async {
    final response = await listTemplatesWithHttpInfo(abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      return await apiClient.deserializeAsync(await _decodeBodyBytes(response), 'AppTemplateCatalog',) as AppTemplateCatalog;

    }
    return null;
  }

  /// 下载器里的种子
  ///
  /// Note: This method returns the HTTP [Response].
  ///
  /// Parameters:
  ///
  /// * [int] downloaderId:
  ///
  /// * [String] state:
  ///
  /// * [String] q:
  ///
  /// * [String] sort:
  ///
  /// * [String] order:
  ///
  /// * [int] page:
  ///
  /// * [int] pageSize:
  Future<Response> listTorrentsWithHttpInfo({ int? downloaderId, String? state, String? q, String? sort, String? order, int? page, int? pageSize, Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/torrents';

    // ignore: prefer_final_locals
    Object? postBody;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    if (downloaderId != null) {
      queryParams.addAll(_queryParams('', 'downloader_id', downloaderId));
    }
    if (state != null) {
      queryParams.addAll(_queryParams('', 'state', state));
    }
    if (q != null) {
      queryParams.addAll(_queryParams('', 'q', q));
    }
    if (sort != null) {
      queryParams.addAll(_queryParams('', 'sort', sort));
    }
    if (order != null) {
      queryParams.addAll(_queryParams('', 'order', order));
    }
    if (page != null) {
      queryParams.addAll(_queryParams('', 'page', page));
    }
    if (pageSize != null) {
      queryParams.addAll(_queryParams('', 'page_size', pageSize));
    }

    const contentTypes = <String>[];


    return apiClient.invokeAPI(
      path,
      'GET',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// 下载器里的种子
  ///
  /// Parameters:
  ///
  /// * [int] downloaderId:
  ///
  /// * [String] state:
  ///
  /// * [String] q:
  ///
  /// * [String] sort:
  ///
  /// * [String] order:
  ///
  /// * [int] page:
  ///
  /// * [int] pageSize:
  Future<AppTorrentPage?> listTorrents({ int? downloaderId, String? state, String? q, String? sort, String? order, int? page, int? pageSize, Future<void>? abortTrigger, }) async {
    final response = await listTorrentsWithHttpInfo(downloaderId: downloaderId, state: state, q: q, sort: sort, order: order, page: page, pageSize: pageSize, abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      return await apiClient.deserializeAsync(await _decodeBodyBytes(response), 'AppTorrentPage',) as AppTorrentPage;

    }
    return null;
  }

  /// 把下载器里的一个种子整理进媒体库（按媒体库的方式硬链接、复制或移动，刮削，通知媒体服务器扫描）
  ///
  /// Note: This method returns the HTTP [Response].
  ///
  /// Parameters:
  ///
  /// * [AppOrganizeInput] appOrganizeInput (required):
  Future<Response> organizeMediaWithHttpInfo(AppOrganizeInput appOrganizeInput, { Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/media/organize';

    // ignore: prefer_final_locals
    Object? postBody = appOrganizeInput;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    const contentTypes = <String>['application/json'];


    return apiClient.invokeAPI(
      path,
      'POST',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// 把下载器里的一个种子整理进媒体库（按媒体库的方式硬链接、复制或移动，刮削，通知媒体服务器扫描）
  ///
  /// Parameters:
  ///
  /// * [AppOrganizeInput] appOrganizeInput (required):
  Future<AppOrganizeResult?> organizeMedia(AppOrganizeInput appOrganizeInput, { Future<void>? abortTrigger, }) async {
    final response = await organizeMediaWithHttpInfo(appOrganizeInput, abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      return await apiClient.deserializeAsync(await _decodeBodyBytes(response), 'AppOrganizeResult',) as AppOrganizeResult;

    }
    return null;
  }

  /// 重新整理订阅下载的一个种子（整季包与单集一样）：按订阅的条目与媒体库，已经整理好的文件不动
  ///
  /// Note: This method returns the HTTP [Response].
  ///
  /// Parameters:
  ///
  /// * [int] id (required):
  ///
  /// * [int] tid (required):
  ///   订阅详情 torrents 里的 id
  Future<Response> organizeSubscriptionTorrentWithHttpInfo(int id, int tid, { Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/subscriptions/{id}/torrents/{tid}/organize'
      .replaceAll('{id}', id.toString())
      .replaceAll('{tid}', tid.toString());

    // ignore: prefer_final_locals
    Object? postBody;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    const contentTypes = <String>[];


    return apiClient.invokeAPI(
      path,
      'POST',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// 重新整理订阅下载的一个种子（整季包与单集一样）：按订阅的条目与媒体库，已经整理好的文件不动
  ///
  /// Parameters:
  ///
  /// * [int] id (required):
  ///
  /// * [int] tid (required):
  ///   订阅详情 torrents 里的 id
  Future<AppOrganizeResult?> organizeSubscriptionTorrent(int id, int tid, { Future<void>? abortTrigger, }) async {
    final response = await organizeSubscriptionTorrentWithHttpInfo(id, tid, abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      return await apiClient.deserializeAsync(await _decodeBodyBytes(response), 'AppOrganizeResult',) as AppOrganizeResult;

    }
    return null;
  }

  /// Performs an HTTP 'POST /brush/tasks/preview' operation and returns the [Response].
  /// Parameters:
  ///
  /// * [AppConfigChange] appConfigChange (required):
  Future<Response> previewBrushTaskWithHttpInfo(AppConfigChange appConfigChange, { Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/brush/tasks/preview';

    // ignore: prefer_final_locals
    Object? postBody = appConfigChange;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    const contentTypes = <String>['application/json'];


    return apiClient.invokeAPI(
      path,
      'POST',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// Parameters:
  ///
  /// * [AppConfigChange] appConfigChange (required):
  Future<AppConfigResult?> previewBrushTask(AppConfigChange appConfigChange, { Future<void>? abortTrigger, }) async {
    final response = await previewBrushTaskWithHttpInfo(appConfigChange, abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      return await apiClient.deserializeAsync(await _decodeBodyBytes(response), 'AppConfigResult',) as AppConfigResult;

    }
    return null;
  }

  /// 预览一次改动（要 app:config 与 app:read）：每个字段改以前、改以后与可能的影响，不保存
  ///
  /// Note: This method returns the HTTP [Response].
  ///
  /// Parameters:
  ///
  /// * [String] resource (required):
  ///   配置的名字，例如 global、downloaders、sites、rss（GET /config 列出全部）
  ///
  /// * [AppConfigChange] appConfigChange (required):
  Future<Response> previewConfigChangeWithHttpInfo(String resource, AppConfigChange appConfigChange, { Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/config/{resource}/preview'
      .replaceAll('{resource}', resource);

    // ignore: prefer_final_locals
    Object? postBody = appConfigChange;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    const contentTypes = <String>['application/json'];


    return apiClient.invokeAPI(
      path,
      'POST',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// 预览一次改动（要 app:config 与 app:read）：每个字段改以前、改以后与可能的影响，不保存
  ///
  /// Parameters:
  ///
  /// * [String] resource (required):
  ///   配置的名字，例如 global、downloaders、sites、rss（GET /config 列出全部）
  ///
  /// * [AppConfigChange] appConfigChange (required):
  Future<AppConfigResult?> previewConfigChange(String resource, AppConfigChange appConfigChange, { Future<void>? abortTrigger, }) async {
    final response = await previewConfigChangeWithHttpInfo(resource, appConfigChange, abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      return await apiClient.deserializeAsync(await _decodeBodyBytes(response), 'AppConfigResult',) as AppConfigResult;

    }
    return null;
  }

  /// 预览整理下载器里的一个种子：认出的条目、媒体库、每个视频的目标位置（不改动任何东西）
  ///
  /// Note: This method returns the HTTP [Response].
  ///
  /// Parameters:
  ///
  /// * [AppOrganizeInput] appOrganizeInput (required):
  Future<Response> previewMediaOrganizeWithHttpInfo(AppOrganizeInput appOrganizeInput, { Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/media/organize/preview';

    // ignore: prefer_final_locals
    Object? postBody = appOrganizeInput;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    const contentTypes = <String>['application/json'];


    return apiClient.invokeAPI(
      path,
      'POST',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// 预览整理下载器里的一个种子：认出的条目、媒体库、每个视频的目标位置（不改动任何东西）
  ///
  /// Parameters:
  ///
  /// * [AppOrganizeInput] appOrganizeInput (required):
  Future<AppOrganizePlan?> previewMediaOrganize(AppOrganizeInput appOrganizeInput, { Future<void>? abortTrigger, }) async {
    final response = await previewMediaOrganizeWithHttpInfo(appOrganizeInput, abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      return await apiClient.deserializeAsync(await _decodeBodyBytes(response), 'AppOrganizePlan',) as AppOrganizePlan;

    }
    return null;
  }

  /// 看一个追剧定时接下来几次什么时候搜（只读，不改订阅；定时不对时回 400 并写明哪里不对）
  ///
  /// Note: This method returns the HTTP [Response].
  ///
  /// Parameters:
  ///
  /// * [AppSchedulePreviewInput] appSchedulePreviewInput (required):
  Future<Response> previewScheduleWithHttpInfo(AppSchedulePreviewInput appSchedulePreviewInput, { Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/subscriptions/schedule/preview';

    // ignore: prefer_final_locals
    Object? postBody = appSchedulePreviewInput;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    const contentTypes = <String>['application/json'];


    return apiClient.invokeAPI(
      path,
      'POST',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// 看一个追剧定时接下来几次什么时候搜（只读，不改订阅；定时不对时回 400 并写明哪里不对）
  ///
  /// Parameters:
  ///
  /// * [AppSchedulePreviewInput] appSchedulePreviewInput (required):
  Future<AppSchedulePreview?> previewSchedule(AppSchedulePreviewInput appSchedulePreviewInput, { Future<void>? abortTrigger, }) async {
    final response = await previewScheduleWithHttpInfo(appSchedulePreviewInput, abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      return await apiClient.deserializeAsync(await _decodeBodyBytes(response), 'AppSchedulePreview',) as AppSchedulePreview;

    }
    return null;
  }

  /// 按编辑页还没保存的表单试搜索（只读：不推送、不写库）
  ///
  /// 用表单里的质量档案、标题包含与排除对站点上的种子，别名、集号规则、剧集组与手填的集数按这一季已有的订阅（没有时按 TMDB）。 站点搜索最晚到收到请求以后 25 秒，到点没回来的站点写进 errors（timed_out 为真），已经回来的照常出结果。 搜索结果缓存 10 分钟：只改包含词、排除词或档案再试，不再去站点搜；有站点出错的那次不进缓存。 同一主体还有一次在跑时回 409 busy；所有主体合计同时两次，满了等 2 秒还满回 503 busy（带 Retry-After）。
  ///
  /// Note: This method returns the HTTP [Response].
  ///
  /// Parameters:
  ///
  /// * [AppSearchPreviewInput] appSearchPreviewInput (required):
  Future<Response> previewSubscriptionSearchWithHttpInfo(AppSearchPreviewInput appSearchPreviewInput, { Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/subscriptions/search/preview';

    // ignore: prefer_final_locals
    Object? postBody = appSearchPreviewInput;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    const contentTypes = <String>['application/json'];


    return apiClient.invokeAPI(
      path,
      'POST',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// 按编辑页还没保存的表单试搜索（只读：不推送、不写库）
  ///
  /// 用表单里的质量档案、标题包含与排除对站点上的种子，别名、集号规则、剧集组与手填的集数按这一季已有的订阅（没有时按 TMDB）。 站点搜索最晚到收到请求以后 25 秒，到点没回来的站点写进 errors（timed_out 为真），已经回来的照常出结果。 搜索结果缓存 10 分钟：只改包含词、排除词或档案再试，不再去站点搜；有站点出错的那次不进缓存。 同一主体还有一次在跑时回 409 busy；所有主体合计同时两次，满了等 2 秒还满回 503 busy（带 Retry-After）。
  ///
  /// Parameters:
  ///
  /// * [AppSearchPreviewInput] appSearchPreviewInput (required):
  Future<AppSearchPreview?> previewSubscriptionSearch(AppSearchPreviewInput appSearchPreviewInput, { Future<void>? abortTrigger, }) async {
    final response = await previewSubscriptionSearchWithHttpInfo(appSearchPreviewInput, abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      return await apiClient.deserializeAsync(await _decodeBodyBytes(response), 'AppSearchPreview',) as AppSearchPreview;

    }
    return null;
  }

  /// 用示例数据渲染一份模板（不保存；模板不对时回 400 并写明哪里不对）
  ///
  /// Note: This method returns the HTTP [Response].
  ///
  /// Parameters:
  ///
  /// * [AppTemplatePreviewInput] appTemplatePreviewInput (required):
  Future<Response> previewTemplateWithHttpInfo(AppTemplatePreviewInput appTemplatePreviewInput, { Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/templates/preview';

    // ignore: prefer_final_locals
    Object? postBody = appTemplatePreviewInput;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    const contentTypes = <String>['application/json'];


    return apiClient.invokeAPI(
      path,
      'POST',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// 用示例数据渲染一份模板（不保存；模板不对时回 400 并写明哪里不对）
  ///
  /// Parameters:
  ///
  /// * [AppTemplatePreviewInput] appTemplatePreviewInput (required):
  Future<AppTemplatePreview?> previewTemplate(AppTemplatePreviewInput appTemplatePreviewInput, { Future<void>? abortTrigger, }) async {
    final response = await previewTemplateWithHttpInfo(appTemplatePreviewInput, abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      return await apiClient.deserializeAsync(await _decodeBodyBytes(response), 'AppTemplatePreview',) as AppTemplatePreview;

    }
    return null;
  }

  /// 把搜索到的种子推送到下载器
  ///
  /// Note: This method returns the HTTP [Response].
  ///
  /// Parameters:
  ///
  /// * [AppPushRequest] appPushRequest (required):
  Future<Response> pushWithHttpInfo(AppPushRequest appPushRequest, { Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/push';

    // ignore: prefer_final_locals
    Object? postBody = appPushRequest;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    const contentTypes = <String>['application/json'];


    return apiClient.invokeAPI(
      path,
      'POST',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// 把搜索到的种子推送到下载器
  ///
  /// Parameters:
  ///
  /// * [AppPushRequest] appPushRequest (required):
  Future<AppPushResult?> push(AppPushRequest appPushRequest, { Future<void>? abortTrigger, }) async {
    final response = await pushWithHttpInfo(appPushRequest, abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      return await apiClient.deserializeAsync(await _decodeBodyBytes(response), 'AppPushResult',) as AppPushResult;

    }
    return null;
  }

  /// 识别一个种子标题：解析名字、年份、季集、规格，按手动纠正与识别词到 TMDB 找对应的条目（不改动任何东西）
  ///
  /// Note: This method returns the HTTP [Response].
  ///
  /// Parameters:
  ///
  /// * [AppRecognizeInput] appRecognizeInput (required):
  Future<Response> recognizeMediaWithHttpInfo(AppRecognizeInput appRecognizeInput, { Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/media/recognize';

    // ignore: prefer_final_locals
    Object? postBody = appRecognizeInput;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    const contentTypes = <String>['application/json'];


    return apiClient.invokeAPI(
      path,
      'POST',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// 识别一个种子标题：解析名字、年份、季集、规格，按手动纠正与识别词到 TMDB 找对应的条目（不改动任何东西）
  ///
  /// Parameters:
  ///
  /// * [AppRecognizeInput] appRecognizeInput (required):
  Future<AppRecognition?> recognizeMedia(AppRecognizeInput appRecognizeInput, { Future<void>? abortTrigger, }) async {
    final response = await recognizeMediaWithHttpInfo(appRecognizeInput, abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      return await apiClient.deserializeAsync(await _decodeBodyBytes(response), 'AppRecognition',) as AppRecognition;

    }
    return null;
  }

  /// 重新刮削一条整理记录所在的电影或剧集（这个媒体库里同一部整理好的都刮削；媒体库要开着刮削）
  ///
  /// Note: This method returns the HTTP [Response].
  ///
  /// Parameters:
  ///
  /// * [int] id (required):
  ///   整理记录的编号（GET /media/history 的 id）
  Future<Response> rescrapeMediaHistoryWithHttpInfo(int id, { Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/media/history/{id}/scrape'
      .replaceAll('{id}', id.toString());

    // ignore: prefer_final_locals
    Object? postBody;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    const contentTypes = <String>[];


    return apiClient.invokeAPI(
      path,
      'POST',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// 重新刮削一条整理记录所在的电影或剧集（这个媒体库里同一部整理好的都刮削；媒体库要开着刮削）
  ///
  /// Parameters:
  ///
  /// * [int] id (required):
  ///   整理记录的编号（GET /media/history 的 id）
  Future<AppRescrapeResult?> rescrapeMediaHistory(int id, { Future<void>? abortTrigger, }) async {
    final response = await rescrapeMediaHistoryWithHttpInfo(id, abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      return await apiClient.deserializeAsync(await _decodeBodyBytes(response), 'AppRescrapeResult',) as AppRescrapeResult;

    }
    return null;
  }

  /// 重新刮削订阅下载的一个种子整理进的电影或剧集（要有整理好的文件）
  ///
  /// Note: This method returns the HTTP [Response].
  ///
  /// Parameters:
  ///
  /// * [int] id (required):
  ///
  /// * [int] tid (required):
  ///   订阅详情 torrents 里的 id
  Future<Response> rescrapeSubscriptionTorrentWithHttpInfo(int id, int tid, { Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/subscriptions/{id}/torrents/{tid}/scrape'
      .replaceAll('{id}', id.toString())
      .replaceAll('{tid}', tid.toString());

    // ignore: prefer_final_locals
    Object? postBody;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    const contentTypes = <String>[];


    return apiClient.invokeAPI(
      path,
      'POST',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// 重新刮削订阅下载的一个种子整理进的电影或剧集（要有整理好的文件）
  ///
  /// Parameters:
  ///
  /// * [int] id (required):
  ///
  /// * [int] tid (required):
  ///   订阅详情 torrents 里的 id
  Future<AppRescrapeResult?> rescrapeSubscriptionTorrent(int id, int tid, { Future<void>? abortTrigger, }) async {
    final response = await rescrapeSubscriptionTorrentWithHttpInfo(id, tid, abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      return await apiClient.deserializeAsync(await _decodeBodyBytes(response), 'AppRescrapeResult',) as AppRescrapeResult;

    }
    return null;
  }

  /// 恢复默认（要 app:write）
  ///
  /// Note: This method returns the HTTP [Response].
  ///
  /// Parameters:
  ///
  /// * [String] type (required):
  ///   事件类型，例如 rss.matched、reply.status、assistant.reply
  Future<Response> resetTemplateWithHttpInfo(String type, { Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/templates/{type}'
      .replaceAll('{type}', type);

    // ignore: prefer_final_locals
    Object? postBody;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    const contentTypes = <String>[];


    return apiClient.invokeAPI(
      path,
      'DELETE',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// 恢复默认（要 app:write）
  ///
  /// Parameters:
  ///
  /// * [String] type (required):
  ///   事件类型，例如 rss.matched、reply.status、assistant.reply
  Future<AppOK?> resetTemplate(String type, { Future<void>? abortTrigger, }) async {
    final response = await resetTemplateWithHttpInfo(type, abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      return await apiClient.deserializeAsync(await _decodeBodyBytes(response), 'AppOK',) as AppOK;

    }
    return null;
  }

  /// 手动恢复一个已触发的站点（可选同时开始保护暂停的种子）；没触发回 409
  ///
  /// Note: This method returns the HTTP [Response].
  ///
  /// Parameters:
  ///
  /// * [String] site (required):
  ///
  /// * [AppGuardResume] appGuardResume:
  Future<Response> resumeRatioGuardWithHttpInfo(String site, { AppGuardResume? appGuardResume, Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/guard/{site}/resume'
      .replaceAll('{site}', site);

    // ignore: prefer_final_locals
    Object? postBody = appGuardResume;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    const contentTypes = <String>['application/json'];


    return apiClient.invokeAPI(
      path,
      'POST',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// 手动恢复一个已触发的站点（可选同时开始保护暂停的种子）；没触发回 409
  ///
  /// Parameters:
  ///
  /// * [String] site (required):
  ///
  /// * [AppGuardResume] appGuardResume:
  Future<AppGuardResumeResult?> resumeRatioGuard(String site, { AppGuardResume? appGuardResume, Future<void>? abortTrigger, }) async {
    final response = await resumeRatioGuardWithHttpInfo(site, appGuardResume: appGuardResume, abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      return await apiClient.deserializeAsync(await _decodeBodyBytes(response), 'AppGuardResumeResult',) as AppGuardResumeResult;

    }
    return null;
  }

  /// 重新整理一条整理记录对应的种子（多半是失败的那条）
  ///
  /// Note: This method returns the HTTP [Response].
  ///
  /// Parameters:
  ///
  /// * [int] id (required):
  ///   整理记录的编号（GET /media/history 的 id）
  Future<Response> retryMediaHistoryWithHttpInfo(int id, { Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/media/history/{id}/retry'
      .replaceAll('{id}', id.toString());

    // ignore: prefer_final_locals
    Object? postBody;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    const contentTypes = <String>[];


    return apiClient.invokeAPI(
      path,
      'POST',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// 重新整理一条整理记录对应的种子（多半是失败的那条）
  ///
  /// Parameters:
  ///
  /// * [int] id (required):
  ///   整理记录的编号（GET /media/history 的 id）
  Future<AppOrganizeResult?> retryMediaHistory(int id, { Future<void>? abortTrigger, }) async {
    final response = await retryMediaHistoryWithHttpInfo(id, abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      return await apiClient.deserializeAsync(await _decodeBodyBytes(response), 'AppOrganizeResult',) as AppOrganizeResult;

    }
    return null;
  }

  /// 设一个制作组的集号规则（这个组已有规则时替换）
  ///
  /// Note: This method returns the HTTP [Response].
  ///
  /// Parameters:
  ///
  /// * [int] id (required):
  ///
  /// * [AppEpisodeRuleInput] appEpisodeRuleInput (required):
  Future<Response> saveEpisodeRuleWithHttpInfo(int id, AppEpisodeRuleInput appEpisodeRuleInput, { Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/subscriptions/{id}/episode-rules'
      .replaceAll('{id}', id.toString());

    // ignore: prefer_final_locals
    Object? postBody = appEpisodeRuleInput;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    const contentTypes = <String>['application/json'];


    return apiClient.invokeAPI(
      path,
      'PUT',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// 设一个制作组的集号规则（这个组已有规则时替换）
  ///
  /// Parameters:
  ///
  /// * [int] id (required):
  ///
  /// * [AppEpisodeRuleInput] appEpisodeRuleInput (required):
  Future<List<AppEpisodeRule>?> saveEpisodeRule(int id, AppEpisodeRuleInput appEpisodeRuleInput, { Future<void>? abortTrigger, }) async {
    final response = await saveEpisodeRuleWithHttpInfo(id, appEpisodeRuleInput, abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      final responseBody = await _decodeBodyBytes(response);
      return (await apiClient.deserializeAsync(responseBody, 'List<AppEpisodeRule>') as List)
        .cast<AppEpisodeRule>()
        .toList(growable: false);

    }
    return null;
  }

  /// 保存一种事件的模板（要 app:write；先用示例数据校验，不对时回 400；两项都空等于恢复默认）
  ///
  /// Note: This method returns the HTTP [Response].
  ///
  /// Parameters:
  ///
  /// * [String] type (required):
  ///   事件类型，例如 rss.matched、reply.status、assistant.reply
  ///
  /// * [AppTemplateInput] appTemplateInput (required):
  Future<Response> saveTemplateWithHttpInfo(String type, AppTemplateInput appTemplateInput, { Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/templates/{type}'
      .replaceAll('{type}', type);

    // ignore: prefer_final_locals
    Object? postBody = appTemplateInput;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    const contentTypes = <String>['application/json'];


    return apiClient.invokeAPI(
      path,
      'PUT',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// 保存一种事件的模板（要 app:write；先用示例数据校验，不对时回 400；两项都空等于恢复默认）
  ///
  /// Parameters:
  ///
  /// * [String] type (required):
  ///   事件类型，例如 rss.matched、reply.status、assistant.reply
  ///
  /// * [AppTemplateInput] appTemplateInput (required):
  Future<AppTemplate?> saveTemplate(String type, AppTemplateInput appTemplateInput, { Future<void>? abortTrigger, }) async {
    final response = await saveTemplateWithHttpInfo(type, appTemplateInput, abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      return await apiClient.deserializeAsync(await _decodeBodyBytes(response), 'AppTemplate',) as AppTemplate;

    }
    return null;
  }

  /// 多站搜索（只要读取权限）
  ///
  /// Note: This method returns the HTTP [Response].
  ///
  /// Parameters:
  ///
  /// * [AppSearchRequest] appSearchRequest (required):
  Future<Response> searchWithHttpInfo(AppSearchRequest appSearchRequest, { Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/search';

    // ignore: prefer_final_locals
    Object? postBody = appSearchRequest;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    const contentTypes = <String>['application/json'];


    return apiClient.invokeAPI(
      path,
      'POST',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// 多站搜索（只要读取权限）
  ///
  /// Parameters:
  ///
  /// * [AppSearchRequest] appSearchRequest (required):
  Future<AppSearchResult?> search(AppSearchRequest appSearchRequest, { Future<void>? abortTrigger, }) async {
    final response = await searchWithHttpInfo(appSearchRequest, abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      return await apiClient.deserializeAsync(await _decodeBodyBytes(response), 'AppSearchResult',) as AppSearchResult;

    }
    return null;
  }

  /// 立即搜索一次
  ///
  /// Note: This method returns the HTTP [Response].
  ///
  /// Parameters:
  ///
  /// * [int] id (required):
  Future<Response> searchSubscriptionWithHttpInfo(int id, { Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/subscriptions/{id}/search'
      .replaceAll('{id}', id.toString());

    // ignore: prefer_final_locals
    Object? postBody;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    const contentTypes = <String>[];


    return apiClient.invokeAPI(
      path,
      'POST',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// 立即搜索一次
  ///
  /// Parameters:
  ///
  /// * [int] id (required):
  Future<AppMessage?> searchSubscription(int id, { Future<void>? abortTrigger, }) async {
    final response = await searchSubscriptionWithHttpInfo(id, abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      return await apiClient.deserializeAsync(await _decodeBodyBytes(response), 'AppMessage',) as AppMessage;

    }
    return null;
  }

  /// 发一条消息并在后台开始回答（同一个会话同时只有一次运行，另一个回 409）
  ///
  /// Note: This method returns the HTTP [Response].
  ///
  /// Parameters:
  ///
  /// * [int] id (required):
  ///
  /// * [AppAssistantSend] appAssistantSend (required):
  Future<Response> sendAssistantMessageWithHttpInfo(int id, AppAssistantSend appAssistantSend, { Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/assistant/conversations/{id}/messages'
      .replaceAll('{id}', id.toString());

    // ignore: prefer_final_locals
    Object? postBody = appAssistantSend;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    const contentTypes = <String>['application/json'];


    return apiClient.invokeAPI(
      path,
      'POST',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// 发一条消息并在后台开始回答（同一个会话同时只有一次运行，另一个回 409）
  ///
  /// Parameters:
  ///
  /// * [int] id (required):
  ///
  /// * [AppAssistantSend] appAssistantSend (required):
  Future<AppAssistantSendResult?> sendAssistantMessage(int id, AppAssistantSend appAssistantSend, { Future<void>? abortTrigger, }) async {
    final response = await sendAssistantMessageWithHttpInfo(id, appAssistantSend, abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      return await apiClient.deserializeAsync(await _decodeBodyBytes(response), 'AppAssistantSendResult',) as AppAssistantSendResult;

    }
    return null;
  }

  /// Performs an HTTP 'POST /brush/tasks/{id}/status' operation and returns the [Response].
  /// Parameters:
  ///
  /// * [int] id (required):
  ///
  /// * [AppBrushStatus] appBrushStatus (required):
  Future<Response> setBrushTaskStatusWithHttpInfo(int id, AppBrushStatus appBrushStatus, { Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/brush/tasks/{id}/status'
      .replaceAll('{id}', id.toString());

    // ignore: prefer_final_locals
    Object? postBody = appBrushStatus;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    const contentTypes = <String>['application/json'];


    return apiClient.invokeAPI(
      path,
      'POST',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// Parameters:
  ///
  /// * [int] id (required):
  ///
  /// * [AppBrushStatus] appBrushStatus (required):
  Future<AppBrushConfig?> setBrushTaskStatus(int id, AppBrushStatus appBrushStatus, { Future<void>? abortTrigger, }) async {
    final response = await setBrushTaskStatusWithHttpInfo(id, appBrushStatus, abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      return await apiClient.deserializeAsync(await _decodeBodyBytes(response), 'AppBrushConfig',) as AppBrushConfig;

    }
    return null;
  }

  /// 暂停或恢复订阅
  ///
  /// Note: This method returns the HTTP [Response].
  ///
  /// Parameters:
  ///
  /// * [int] id (required):
  ///
  /// * [AppSubscriptionStatus] appSubscriptionStatus (required):
  Future<Response> setSubscriptionStatusWithHttpInfo(int id, AppSubscriptionStatus appSubscriptionStatus, { Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/subscriptions/{id}/status'
      .replaceAll('{id}', id.toString());

    // ignore: prefer_final_locals
    Object? postBody = appSubscriptionStatus;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    const contentTypes = <String>['application/json'];


    return apiClient.invokeAPI(
      path,
      'POST',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// 暂停或恢复订阅
  ///
  /// Parameters:
  ///
  /// * [int] id (required):
  ///
  /// * [AppSubscriptionStatus] appSubscriptionStatus (required):
  Future<AppSubscription?> setSubscriptionStatus(int id, AppSubscriptionStatus appSubscriptionStatus, { Future<void>? abortTrigger, }) async {
    final response = await setSubscriptionStatusWithHttpInfo(id, appSubscriptionStatus, abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      return await apiClient.deserializeAsync(await _decodeBodyBytes(response), 'AppSubscription',) as AppSubscription;

    }
    return null;
  }

  /// 跳过这一集（不追），或重新要它
  ///
  /// Note: This method returns the HTTP [Response].
  ///
  /// Parameters:
  ///
  /// * [int] id (required):
  ///
  /// * [int] n (required):
  ///   集号（TMDB 这一季的第几集）
  ///
  /// * [AppEpisodeSkip] appEpisodeSkip (required):
  Future<Response> skipSubscriptionEpisodeWithHttpInfo(int id, int n, AppEpisodeSkip appEpisodeSkip, { Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/subscriptions/{id}/episodes/{n}/skip'
      .replaceAll('{id}', id.toString())
      .replaceAll('{n}', n.toString());

    // ignore: prefer_final_locals
    Object? postBody = appEpisodeSkip;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    const contentTypes = <String>['application/json'];


    return apiClient.invokeAPI(
      path,
      'POST',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// 跳过这一集（不追），或重新要它
  ///
  /// Parameters:
  ///
  /// * [int] id (required):
  ///
  /// * [int] n (required):
  ///   集号（TMDB 这一季的第几集）
  ///
  /// * [AppEpisodeSkip] appEpisodeSkip (required):
  Future<List<AppEpisode>?> skipSubscriptionEpisode(int id, int n, AppEpisodeSkip appEpisodeSkip, { Future<void>? abortTrigger, }) async {
    final response = await skipSubscriptionEpisodeWithHttpInfo(id, n, appEpisodeSkip, abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      final responseBody = await _decodeBodyBytes(response);
      return (await apiClient.deserializeAsync(responseBody, 'List<AppEpisode>') as List)
        .cast<AppEpisode>()
        .toList(growable: false);

    }
    return null;
  }

  /// 暂停、继续、删除种子
  ///
  /// Note: This method returns the HTTP [Response].
  ///
  /// Parameters:
  ///
  /// * [AppTorrentActionsRequest] appTorrentActionsRequest (required):
  Future<Response> torrentActionsWithHttpInfo(AppTorrentActionsRequest appTorrentActionsRequest, { Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/torrents/actions';

    // ignore: prefer_final_locals
    Object? postBody = appTorrentActionsRequest;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    const contentTypes = <String>['application/json'];


    return apiClient.invokeAPI(
      path,
      'POST',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// 暂停、继续、删除种子
  ///
  /// Parameters:
  ///
  /// * [AppTorrentActionsRequest] appTorrentActionsRequest (required):
  Future<AppTorrentActionsResult?> torrentActions(AppTorrentActionsRequest appTorrentActionsRequest, { Future<void>? abortTrigger, }) async {
    final response = await torrentActionsWithHttpInfo(appTorrentActionsRequest, abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      return await apiClient.deserializeAsync(await _decodeBodyBytes(response), 'AppTorrentActionsResult',) as AppTorrentActionsResult;

    }
    return null;
  }

  /// 按做完的查找彻底删除一个种子
  ///
  /// 先现读各下载器复查：有下载器读不到、目录有重复挂载时回 503（unavailable），什么都不删。然后（默认）暂停下载过它的订阅， 再删这个种子与查找时列出、现在仍用着这些文件的关联种子（都连数据，受保护的要在 confirm_protected 里确认；数据还有不删的种子 或别的整理记录在用时只删种子，数据留着），再连文件删它整理进库的记录（deletable 为假的不删），最后删找到的其他位置的链接 （删前逐个核对还是同一个文件、不是软链接）。只用着一部分的种子（partial）与可能在用的种子（unknown）不删，它们用着的链接也不删。 查找没做完回 400，查找结果不在了回 404，查找以后种子整理出的文件、种子或路径映射变了，或者有查找时没列出的种子也用上了这些文件， 回 409（stale，要重新查找）。
  ///
  /// Note: This method returns the HTTP [Response].
  ///
  /// Parameters:
  ///
  /// * [AppPurgeRequest] appPurgeRequest (required):
  Future<Response> torrentPurgeWithHttpInfo(AppPurgeRequest appPurgeRequest, { Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/torrents/purge';

    // ignore: prefer_final_locals
    Object? postBody = appPurgeRequest;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    const contentTypes = <String>['application/json'];


    return apiClient.invokeAPI(
      path,
      'POST',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// 按做完的查找彻底删除一个种子
  ///
  /// 先现读各下载器复查：有下载器读不到、目录有重复挂载时回 503（unavailable），什么都不删。然后（默认）暂停下载过它的订阅， 再删这个种子与查找时列出、现在仍用着这些文件的关联种子（都连数据，受保护的要在 confirm_protected 里确认；数据还有不删的种子 或别的整理记录在用时只删种子，数据留着），再连文件删它整理进库的记录（deletable 为假的不删），最后删找到的其他位置的链接 （删前逐个核对还是同一个文件、不是软链接）。只用着一部分的种子（partial）与可能在用的种子（unknown）不删，它们用着的链接也不删。 查找没做完回 400，查找结果不在了回 404，查找以后种子整理出的文件、种子或路径映射变了，或者有查找时没列出的种子也用上了这些文件， 回 409（stale，要重新查找）。
  ///
  /// Parameters:
  ///
  /// * [AppPurgeRequest] appPurgeRequest (required):
  Future<AppPurgeResult?> torrentPurge(AppPurgeRequest appPurgeRequest, { Future<void>? abortTrigger, }) async {
    final response = await torrentPurgeWithHttpInfo(appPurgeRequest, abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      return await apiClient.deserializeAsync(await _decodeBodyBytes(response), 'AppPurgeResult',) as AppPurgeResult;

    }
    return null;
  }

  /// 开始查找一个种子的其他硬链接与关联种子（彻底删除前）
  ///
  /// 后台查找，马上回查找的样子；之后用 GET /torrents/purge/scans/{id} 看进度。要找的文件是这个种子的数据文件与它整理进库的文件， 找的目录是 pt-tools 看得到的（媒体库、目录监控、路径映射的本地目录、种子的保存目录）。路径只给文件名与根目录的名字。 同一个种子 30 分钟内再查回同一次查找。种子不在下载器里时回 404；整理入库没在运行时回 503。 主机的 GET /meta 的 features 里有 torrent_purge 时才提供这个接口。
  ///
  /// Note: This method returns the HTTP [Response].
  ///
  /// Parameters:
  ///
  /// * [AppPurgeScanRequest] appPurgeScanRequest (required):
  Future<Response> torrentPurgeScanWithHttpInfo(AppPurgeScanRequest appPurgeScanRequest, { Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/torrents/purge/scan';

    // ignore: prefer_final_locals
    Object? postBody = appPurgeScanRequest;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    const contentTypes = <String>['application/json'];


    return apiClient.invokeAPI(
      path,
      'POST',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// 开始查找一个种子的其他硬链接与关联种子（彻底删除前）
  ///
  /// 后台查找，马上回查找的样子；之后用 GET /torrents/purge/scans/{id} 看进度。要找的文件是这个种子的数据文件与它整理进库的文件， 找的目录是 pt-tools 看得到的（媒体库、目录监控、路径映射的本地目录、种子的保存目录）。路径只给文件名与根目录的名字。 同一个种子 30 分钟内再查回同一次查找。种子不在下载器里时回 404；整理入库没在运行时回 503。 主机的 GET /meta 的 features 里有 torrent_purge 时才提供这个接口。
  ///
  /// Parameters:
  ///
  /// * [AppPurgeScanRequest] appPurgeScanRequest (required):
  Future<AppPurgeScan?> torrentPurgeScan(AppPurgeScanRequest appPurgeScanRequest, { Future<void>? abortTrigger, }) async {
    final response = await torrentPurgeScanWithHttpInfo(appPurgeScanRequest, abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      return await apiClient.deserializeAsync(await _decodeBodyBytes(response), 'AppPurgeScan',) as AppPurgeScan;

    }
    return null;
  }

  /// 查找的进度与结果
  ///
  /// 查找结果只留 30 分钟，过期或不是种子的查找回 404。
  ///
  /// Note: This method returns the HTTP [Response].
  ///
  /// Parameters:
  ///
  /// * [String] id (required):
  Future<Response> torrentPurgeScanGetWithHttpInfo(String id, { Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/torrents/purge/scans/{id}'
      .replaceAll('{id}', id);

    // ignore: prefer_final_locals
    Object? postBody;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    const contentTypes = <String>[];


    return apiClient.invokeAPI(
      path,
      'GET',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// 查找的进度与结果
  ///
  /// 查找结果只留 30 分钟，过期或不是种子的查找回 404。
  ///
  /// Parameters:
  ///
  /// * [String] id (required):
  Future<AppPurgeScan?> torrentPurgeScanGet(String id, { Future<void>? abortTrigger, }) async {
    final response = await torrentPurgeScanGetWithHttpInfo(id, abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      return await apiClient.deserializeAsync(await _decodeBodyBytes(response), 'AppPurgeScan',) as AppPurgeScan;

    }
    return null;
  }

  /// 把一段录音交给服务端配的 Voltip 识别成文字（状态里 voice 为真时才有用；Voltip 的地址与令牌只在服务端）
  ///
  /// 请求体是 16 kHz 单声道 16 位的 WAV，最多 20 MB；经远程中继时一次请求最多 16 MB，App 最长录 5 分钟（约 9.6 MB）。 没配语音输入回 409 voice_disabled；不是 WAV 或识别语言不对回 400；太大回 413 too_large；Voltip 连不上或出错回 502 upstream。
  ///
  /// Note: This method returns the HTTP [Response].
  ///
  /// Parameters:
  ///
  /// * [MultipartFile] body (required):
  ///
  /// * [String] language:
  ///   识别语言（zh、en 这样的代码，或者 auto）；不给时用服务端设置里的
  Future<Response> transcribeAssistantVoiceWithHttpInfo(MultipartFile body, { String? language, Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/assistant/transcribe';

    // ignore: prefer_final_locals
    Object? postBody = body;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    if (language != null) {
      queryParams.addAll(_queryParams('', 'language', language));
    }

    const contentTypes = <String>['audio/wav'];


    return apiClient.invokeAPI(
      path,
      'POST',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// 把一段录音交给服务端配的 Voltip 识别成文字（状态里 voice 为真时才有用；Voltip 的地址与令牌只在服务端）
  ///
  /// 请求体是 16 kHz 单声道 16 位的 WAV，最多 20 MB；经远程中继时一次请求最多 16 MB，App 最长录 5 分钟（约 9.6 MB）。 没配语音输入回 409 voice_disabled；不是 WAV 或识别语言不对回 400；太大回 413 too_large；Voltip 连不上或出错回 502 upstream。
  ///
  /// Parameters:
  ///
  /// * [MultipartFile] body (required):
  ///
  /// * [String] language:
  ///   识别语言（zh、en 这样的代码，或者 auto）；不给时用服务端设置里的
  Future<AppTranscript?> transcribeAssistantVoice(MultipartFile body, { String? language, Future<void>? abortTrigger, }) async {
    final response = await transcribeAssistantVoiceWithHttpInfo(body, language: language, abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      return await apiClient.deserializeAsync(await _decodeBodyBytes(response), 'AppTranscript',) as AppTranscript;

    }
    return null;
  }

  /// 这一集不受版本锁限制（换别的组或分辨率，并马上搜一次），或恢复版本锁
  ///
  /// Note: This method returns the HTTP [Response].
  ///
  /// Parameters:
  ///
  /// * [int] id (required):
  ///
  /// * [int] n (required):
  ///   集号（TMDB 这一季的第几集）
  ///
  /// * [AppEpisodeUnlock] appEpisodeUnlock (required):
  Future<Response> unlockSubscriptionEpisodeWithHttpInfo(int id, int n, AppEpisodeUnlock appEpisodeUnlock, { Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/subscriptions/{id}/episodes/{n}/unlock'
      .replaceAll('{id}', id.toString())
      .replaceAll('{n}', n.toString());

    // ignore: prefer_final_locals
    Object? postBody = appEpisodeUnlock;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    const contentTypes = <String>['application/json'];


    return apiClient.invokeAPI(
      path,
      'POST',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// 这一集不受版本锁限制（换别的组或分辨率，并马上搜一次），或恢复版本锁
  ///
  /// Parameters:
  ///
  /// * [int] id (required):
  ///
  /// * [int] n (required):
  ///   集号（TMDB 这一季的第几集）
  ///
  /// * [AppEpisodeUnlock] appEpisodeUnlock (required):
  Future<List<AppEpisode>?> unlockSubscriptionEpisode(int id, int n, AppEpisodeUnlock appEpisodeUnlock, { Future<void>? abortTrigger, }) async {
    final response = await unlockSubscriptionEpisodeWithHttpInfo(id, n, appEpisodeUnlock, abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      final responseBody = await _decodeBodyBytes(response);
      return (await apiClient.deserializeAsync(responseBody, 'List<AppEpisode>') as List)
        .cast<AppEpisode>()
        .toList(growable: false);

    }
    return null;
  }

  /// Performs an HTTP 'PUT /brush/tasks/{id}' operation and returns the [Response].
  /// Parameters:
  ///
  /// * [int] id (required):
  ///
  /// * [AppBrushInput] appBrushInput (required):
  Future<Response> updateBrushTaskWithHttpInfo(int id, AppBrushInput appBrushInput, { Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/brush/tasks/{id}'
      .replaceAll('{id}', id.toString());

    // ignore: prefer_final_locals
    Object? postBody = appBrushInput;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    const contentTypes = <String>['application/json'];


    return apiClient.invokeAPI(
      path,
      'PUT',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// Parameters:
  ///
  /// * [int] id (required):
  ///
  /// * [AppBrushInput] appBrushInput (required):
  Future<AppBrushConfig?> updateBrushTask(int id, AppBrushInput appBrushInput, { Future<void>? abortTrigger, }) async {
    final response = await updateBrushTaskWithHttpInfo(id, appBrushInput, abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      return await apiClient.deserializeAsync(await _decodeBodyBytes(response), 'AppBrushConfig',) as AppBrushConfig;

    }
    return null;
  }

  /// 修改订阅的设置（只改给了的字段；条目与季不能改）
  ///
  /// Note: This method returns the HTTP [Response].
  ///
  /// Parameters:
  ///
  /// * [int] id (required):
  ///
  /// * [AppSubscriptionUpdate] appSubscriptionUpdate (required):
  Future<Response> updateSubscriptionWithHttpInfo(int id, AppSubscriptionUpdate appSubscriptionUpdate, { Future<void>? abortTrigger, }) async {
    // ignore: prefer_const_declarations
    final path = r'/subscriptions/{id}'
      .replaceAll('{id}', id.toString());

    // ignore: prefer_final_locals
    Object? postBody = appSubscriptionUpdate;

    final queryParams = <QueryParam>[];
    final headerParams = <String, String>{};
    final formParams = <String, String>{};

    const contentTypes = <String>['application/json'];


    return apiClient.invokeAPI(
      path,
      'PUT',
      queryParams,
      postBody,
      headerParams,
      formParams,
      contentTypes.isEmpty ? null : contentTypes.first,
      abortTrigger: abortTrigger,
    );
  }

  /// 修改订阅的设置（只改给了的字段；条目与季不能改）
  ///
  /// Parameters:
  ///
  /// * [int] id (required):
  ///
  /// * [AppSubscriptionUpdate] appSubscriptionUpdate (required):
  Future<AppSubscription?> updateSubscription(int id, AppSubscriptionUpdate appSubscriptionUpdate, { Future<void>? abortTrigger, }) async {
    final response = await updateSubscriptionWithHttpInfo(id, appSubscriptionUpdate, abortTrigger: abortTrigger,);
    if (response.statusCode >= HttpStatus.badRequest) {
      throw ApiException(response.statusCode, await _decodeBodyBytes(response));
    }
    // When a remote server returns no body with a status of 204, we shall not decode it.
    // At the time of writing this, `dart:convert` will throw an "Unexpected end of input"
    // FormatException when trying to decode an empty string.
    if (response.body.isNotEmpty && response.statusCode != HttpStatus.noContent) {
      return await apiClient.deserializeAsync(await _decodeBodyBytes(response), 'AppSubscription',) as AppSubscription;

    }
    return null;
  }
}
