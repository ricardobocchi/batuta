import 'dart:async';
import 'dart:io';

import 'package:flutter/services.dart';
import 'package:push_notification/push_notification.dart';

import 'store.dart';

/// Registra o aparelho para receber notificações e percebe quando uma delas abre o aplicativo.
class Push {
  Push(this._store, {bool? ios}) : _ios = ios ?? Platform.isIOS;

  final Store _store;
  final bool _ios;
  static const _native = MethodChannel('batuta/push'); // MainActivity.kt

  late final PushNotification _plugin;
  late final void Function() _onTap;
  bool _registered = false;

  void start(void Function() onTap) {
    _onTap = onTap;
    _plugin = PushNotification(
      onRegister: (r) async {
        if (r.status != PushResultStatus.Success || r.message.isEmpty) return;
        _plugin.registerMessageReceivedListener();
        await _store.registerPush(r.message, _ios ? 'ios' : 'android');
      },
      onMessageReceived: (_) async {}, // com o aplicativo aberto, a tela já mostra a pendência
      onPushAppOpen: (_) async => _onTap(), // só no iOS
    );
    _store.addListener(_onStore);
    unawaited(checkTap());
  }

  /// A cada entrada e a cada abertura, porque o token do aparelho pode mudar.
  void _onStore() {
    if (_registered == _store.signedIn) return;
    _registered = _store.signedIn;
    if (_registered) unawaited(_register());
  }

  Future<void> _register() async {
    if (_ios || (await _native.invokeMethod<bool>('prepare') ?? false)) _plugin.register();
  }

  Future<void> checkTap() async {
    if (!_ios && (await _native.invokeMethod<bool>('takeTap') ?? false)) _onTap();
  }
}
