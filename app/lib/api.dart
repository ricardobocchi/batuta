import 'dart:async';
import 'dart:convert';

import 'package:flutter/foundation.dart';
import 'package:http/http.dart' as http;

typedef Json = Map<String, dynamic>;

class ApiException implements Exception {
  ApiException(this.status, this.message);

  /// 0: o servidor não respondeu.
  final int status;
  final String message;
  @override
  String toString() => message;
}

/// Confere o endereço digitado. Sem HTTPS a senha passaria aberta pela rede.
Uri parseServer(String text, {bool allowHttp = kDebugMode}) {
  var value = text.trim();
  if (!value.contains('://')) value = 'https://$value';
  final uri = Uri.tryParse(value);
  if (uri == null || uri.host.isEmpty || !['https', 'http'].contains(uri.scheme)) {
    throw const FormatException('Endereço inválido. Exemplo: batuta.exemplo.com');
  }
  if (uri.scheme == 'http' && !allowHttp) {
    throw const FormatException('Use um endereço com HTTPS.');
  }
  return Uri(scheme: uri.scheme, host: uri.host, port: uri.hasPort ? uri.port : null);
}

/// Cliente da API do Batuta, autenticado por token.
class Api {
  Api(this.server, {this.token, http.Client? client}) : _client = client ?? http.Client();

  final Uri server;
  final String? token;
  final http.Client _client;

  static const _timeout = Duration(seconds: 20);

  /// O servidor manda um sinal a cada 20 segundos; sem ele, a conexão morreu.
  static const _silence = Duration(seconds: 45);

  Map<String, String> get _headers => {'X-BATUTA': '1', if (token != null) 'Authorization': 'Bearer $token'};

  Future<dynamic> get(String path) => _call('GET', path, null);
  Future<dynamic> post(String path, [Json body = const {}]) => _call('POST', path, body);

  Future<dynamic> _call(String method, String path, Json? body) async {
    final request = http.Request(method, server.resolve('/api$path'))
      ..headers.addAll(_headers)
      ..followRedirects = false; // o token não pode seguir para outro endereço
    if (body != null) {
      request.headers['Content-Type'] = 'application/json';
      request.body = jsonEncode(body);
    }
    final http.Response response;
    try {
      response = await http.Response.fromStream(await _client.send(request).timeout(_timeout)).timeout(_timeout);
    } on Exception {
      throw ApiException(0, 'Sem conexão com o servidor.');
    }
    dynamic data;
    try {
      data = response.body.isEmpty ? null : jsonDecode(utf8.decode(response.bodyBytes));
    } on FormatException {
      data = null; // ex.: página de erro de um proxy
    }
    if (response.statusCode >= 200 && response.statusCode < 300) return data;
    final message = data is Json ? data['error'] as String? : null;
    throw ApiException(response.statusCode, message ?? 'Erro ${response.statusCode}');
  }

  /// Avisos do servidor. O primeiro, vazio, indica que a conexão abriu.
  /// Não é um gerador: cancelar precisa encerrar a conexão na hora, e não no próximo aviso.
  Stream<Json> changes() {
    final request = http.Request('GET', server.resolve('/api/stream'))
      ..headers.addAll(_headers)
      ..followRedirects = false;
    return Stream.fromFuture(_client.send(request).timeout(_timeout)).asyncExpand((response) {
      if (response.statusCode != 200) {
        throw ApiException(response.statusCode, 'Erro ${response.statusCode}');
      }
      return response.stream
          .timeout(_silence)
          .transform(utf8.decoder)
          .transform(const LineSplitter())
          .where((line) => line.startsWith('data: '))
          .map((line) => jsonDecode(line.substring(6)) as Json);
    });
  }

  void close() => _client.close();
}
