import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:material_ui/material_ui.dart';

import 'push.dart';
import 'store.dart';
import 'ui/home.dart';
import 'ui/login.dart';
import 'ui/theme.dart';

void main() {
  WidgetsFlutterBinding.ensureInitialized();
  final store = Store(SecureSession());
  runApp(BatutaApp(store: store, push: Push(store)));
  store.start();
}

/// Guarda o token cifrado pelo sistema, só neste aparelho.
class SecureSession implements SessionStorage {
  static const _storage = FlutterSecureStorage(
    iOptions: IOSOptions(accessibility: KeychainAccessibility.first_unlock_this_device),
  );

  @override
  Future<(String, String)?> read() async {
    final server = await _storage.read(key: 'server');
    final token = await _storage.read(key: 'token');
    return server == null || token == null ? null : (server, token);
  }

  @override
  Future<void> write(String server, String token) async {
    await _storage.write(key: 'server', value: server);
    await _storage.write(key: 'token', value: token);
  }

  @override
  Future<void> clear() => _storage.delete(key: 'token');
}

class BatutaApp extends StatefulWidget {
  const BatutaApp({super.key, required this.store, this.push});
  final Store store;
  final Push? push;

  @override
  State<BatutaApp> createState() => _BatutaAppState();
}

class _BatutaAppState extends State<BatutaApp> {
  late final AppLifecycleListener _lifecycle;
  final _navigator = GlobalKey<NavigatorState>();
  bool _signedIn = false;

  @override
  void initState() {
    super.initState();
    _lifecycle = AppLifecycleListener(
      onHide: () => widget.store.setActive(false),
      onShow: () => widget.store.setActive(true),
      onResume: () => widget.push?.checkTap(),
    );
    widget.store.addListener(_onStore);
    widget.push?.start(_showInbox);
  }

  void _showInbox() {
    _navigator.currentState?.popUntil((r) => r.isFirst);
    widget.store.showTab(0);
  }

  /// A sessão pode acabar com uma tarefa aberta: fecha tudo até a tela de entrada.
  void _onStore() {
    if (_signedIn && !widget.store.signedIn) _navigator.currentState?.popUntil((r) => r.isFirst);
    _signedIn = widget.store.signedIn;
  }

  @override
  void dispose() {
    widget.store.removeListener(_onStore);
    _lifecycle.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => MaterialApp(
    title: 'Batuta',
    navigatorKey: _navigator,
    debugShowCheckedModeBanner: false,
    theme: buildTheme(Brightness.light),
    darkTheme: buildTheme(Brightness.dark),
    locale: const Locale('pt', 'BR'),
    supportedLocales: const [Locale('pt', 'BR')],
    localizationsDelegates: GlobalMaterialLocalizations.delegates,
    home: ListenableBuilder(
      listenable: widget.store,
      builder: (context, _) {
        if (!widget.store.ready) return const Scaffold(body: Center(child: CircularProgressIndicator()));
        return widget.store.signedIn ? HomeScreen(store: widget.store) : LoginScreen(store: widget.store);
      },
    ),
  );
}
