import 'package:material_ui/material_ui.dart';

import '../store.dart';
import 'common.dart';

class LoginScreen extends StatefulWidget {
  const LoginScreen({super.key, required this.store});
  final Store store;

  @override
  State<LoginScreen> createState() => _LoginScreenState();
}

class _LoginScreenState extends State<LoginScreen> with Busy {
  late final _server = TextEditingController(text: widget.store.server);
  final _user = TextEditingController();
  final _password = TextEditingController();
  final _code = TextEditingController();
  bool _needsCode = false;

  @override
  void dispose() {
    for (final c in [_server, _user, _password, _code]) {
      c.dispose();
    }
    super.dispose();
  }

  Future<void> _submit() => run(() async {
    final done = await widget.store.signIn(_server.text, _user.text.trim(), _password.text, _code.text);
    if (!done && mounted) setState(() => _needsCode = true);
  });

  @override
  Widget build(BuildContext context) => Scaffold(
    body: SafeArea(
      child: Center(
        child: SingleChildScrollView(
          padding: const EdgeInsets.all(24),
          child: ConstrainedBox(
            constraints: const BoxConstraints(maxWidth: 420),
            child: AutofillGroup(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                spacing: 16,
                children: [
                  Text('Batuta', style: Theme.of(context).textTheme.headlineMedium),
                  TextField(
                    controller: _server,
                    keyboardType: TextInputType.url,
                    autocorrect: false,
                    textInputAction: TextInputAction.next,
                    decoration: const InputDecoration(labelText: 'Servidor', hintText: 'batuta.exemplo.com'),
                  ),
                  TextField(
                    controller: _user,
                    autocorrect: false,
                    autofillHints: const [AutofillHints.username],
                    textInputAction: TextInputAction.next,
                    decoration: const InputDecoration(labelText: 'Usuário'),
                  ),
                  TextField(
                    controller: _password,
                    obscureText: true,
                    autofillHints: const [AutofillHints.password],
                    onSubmitted: (_) => _submit(),
                    decoration: const InputDecoration(labelText: 'Senha'),
                  ),
                  if (_needsCode)
                    TextField(
                      controller: _code,
                      autofocus: true,
                      autocorrect: false,
                      autofillHints: const [AutofillHints.oneTimeCode],
                      onSubmitted: (_) => _submit(),
                      decoration: const InputDecoration(
                        labelText: 'Código de verificação',
                        helperMaxLines: 2,
                        helperText: 'Do aplicativo de autenticação, ou um código de recuperação',
                      ),
                    ),
                  FilledButton(onPressed: busy ? null : _submit, child: const Text('Entrar')),
                  failureText(context),
                ],
              ),
            ),
          ),
        ),
      ),
    ),
  );
}
