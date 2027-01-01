import 'package:material_ui/material_ui.dart';

import '../labels.dart';

/// As mesmas cores do painel.
class Palette extends ThemeExtension<Palette> {
  const Palette({
    required this.soft,
    required this.line,
    required this.sunken,
    required this.wait,
    required this.waitBg,
    required this.waitLine,
    required this.run,
    required this.bad,
  });

  final Color soft, line, sunken, wait, waitBg, waitLine, run, bad;

  static Palette of(BuildContext context) => Theme.of(context).extension<Palette>()!;

  Color tone(Tone t) => switch (t) {
    Tone.wait => wait,
    Tone.run => run,
    Tone.bad => bad,
    Tone.soft => soft,
  };

  @override
  Palette copyWith() => this;
  @override
  Palette lerp(Palette? other, double t) => t < 0.5 ? this : other ?? this;
}

const _light = Palette(
  soft: Color(0xff566372),
  line: Color(0xffd5dce4),
  sunken: Color(0xffe9edf2),
  wait: Color(0xff8f5400),
  waitBg: Color(0xfffff1d8),
  waitLine: Color(0xffecc684),
  run: Color(0xff0b6e63),
  bad: Color(0xffb0271f),
);
const _dark = Palette(
  soft: Color(0xff98a4b3),
  line: Color(0xff2c343f),
  sunken: Color(0xff14181d),
  wait: Color(0xffffc163),
  waitBg: Color(0xff2f2615),
  waitLine: Color(0xff5e4a21),
  run: Color(0xff5fd6c4),
  bad: Color(0xffff938a),
);

ThemeData buildTheme(Brightness brightness) {
  final dark = brightness == Brightness.dark;
  final p = dark ? _dark : _light;
  final ink = dark ? const Color(0xffe8ecf1) : const Color(0xff18212b);
  final surface = dark ? const Color(0xff1a1f26) : const Color(0xffffffff);
  final bg = dark ? const Color(0xff0f1216) : const Color(0xfff3f5f8);
  final scheme = ColorScheme(
    brightness: brightness,
    primary: dark ? const Color(0xff7db4ff) : const Color(0xff1c5fc4),
    onPrimary: dark ? const Color(0xff0b1a2e) : const Color(0xffffffff),
    secondary: p.soft,
    onSecondary: surface,
    secondaryContainer: dark ? const Color(0xff1c2b40) : const Color(0xffe2ecfb),
    onSecondaryContainer: ink,
    error: p.bad,
    onError: surface,
    surface: surface,
    onSurface: ink,
    onSurfaceVariant: p.soft,
    outline: p.line,
    outlineVariant: p.line,
    surfaceTint: surface,
  );
  final radius = BorderRadius.circular(12);
  return ThemeData(
    colorScheme: scheme,
    scaffoldBackgroundColor: bg,
    extensions: [p],
    appBarTheme: AppBarTheme(backgroundColor: bg, scrolledUnderElevation: 0),
    navigationBarTheme: NavigationBarThemeData(backgroundColor: p.sunken),
    inputDecorationTheme: InputDecorationTheme(
      filled: true,
      fillColor: surface,
      border: OutlineInputBorder(
        borderRadius: radius,
        borderSide: BorderSide(color: p.line),
      ),
      enabledBorder: OutlineInputBorder(
        borderRadius: radius,
        borderSide: BorderSide(color: p.line),
      ),
    ),
  );
}
