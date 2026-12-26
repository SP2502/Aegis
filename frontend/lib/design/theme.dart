import 'package:flutter/material.dart';

/// First Light & Neo-Minimalism v2.0 Design Tokens for AEGIS Desktop.
class AegisColors {
  // Dark Theme Tokens (Primary / Default)
  static const bgBaseDark = Color(0xFF0B0E17);
  static const surface1Dark = Color(0xFF131826);
  static const surface2Dark = Color(0xFF1C2334);
  static const surface3Dark = Color(0xFF273046);
  static const subtleBorderDark = Color(0xFF212A3D);
  static const strongBorderDark = Color(0xFF3B4661);
  static const primaryTextDark = Color(0xFFF3F5FA);
  static const secondaryTextDark = Color(0xFFA6AFC5);
  static const tertiaryTextDark = Color(0xFF8A94AD);
  static const sunriseAccentDark = Color(
    0xFFFFB482,
  ); // Restrained sunrise warm accent
  static const primaryCtaBgDark = Color(
    0xFFFFFFFF,
  ); // High-contrast white CTA pill
  static const primaryCtaTextDark = Color(0xFF0B0E17);
  static const successDark = Color(0xFF56D9A6);
  static const successContainerDark = Color(0xFF122B2A);
  static const warningDark = Color(0xFFF5C563);
  static const warningContainerDark = Color(0xFF2D271C);
  static const errorDark = Color(0xFFFF8C8C);
  static const errorContainerDark = Color(0xFF331C26);

  // Light Theme Tokens (Fully Supported Alternative)
  static const bgBaseLight = Color(0xFFF3F5FB);
  static const surface1Light = Color(0xFFFFFFFF);
  static const surface2Light = Color(0xFFEAEEF7);
  static const surface3Light = Color(0xFFDBE1EE);
  static const subtleBorderLight = Color(0xFFE0E6F1);
  static const strongBorderLight = Color(0xFFBEC8DB);
  static const primaryTextLight = Color(0xFF131A2B);
  static const secondaryTextLight = Color(0xFF48536C);
  static const tertiaryTextLight = Color(0xFF5D6984);
  static const sunriseAccentLight = Color(0xFFAD4F16);
  static const primaryCtaBgLight = Color(0xFF131A2B);
  static const primaryCtaTextLight = Color(0xFFFFFFFF);
  static const successLight = Color(0xFF0E8A61);
  static const successTextLight = Color(
    0xFF08704D,
  ); // Accessible high-contrast text on white
  static const successContainerLight = Color(0xFFE2F5EE);
  static const warningLight = Color(0xFFD97706);
  static const warningTextLight = Color(
    0xFF8F5406,
  ); // Accessible high-contrast text on white
  static const warningContainerLight = Color(0xFFFCF1DC);
  static const errorLight = Color(0xFFC62F3B);
  static const errorContainerLight = Color(0xFFFCE9EB);

  // Backward-compatible semantic aliases
  static const bgBase = bgBaseLight;
  static const bgSurface = surface1Light;
  static const textPrimaryLight = primaryTextLight;
  static const textSecondaryLight = secondaryTextLight;
  static const textPrimaryDark = primaryTextDark;
  static const textSecondaryDark = secondaryTextDark;
  static const canvasLight = bgBaseLight;
  static const surfaceLight = surface1Light;
  static const borderLight = subtleBorderLight;
  static const sidebarLight = surface2Light;
  static const canvasDark = bgBaseDark;
  static const surfaceDark = surface1Dark;
  static const borderDark = subtleBorderDark;
  static const sidebarDark = bgBaseDark;
  static const brandPrimary = sunriseAccentLight;
  static const brandPrimaryDark = sunriseAccentDark;
  static const accentOn = successLight;
  static const accentOnDark = successDark;
  static const accentOff = errorLight;
  static const accentOffDark = errorDark;
  static const emerald = successLight;
  static const emeraldDark = successDark;
  static const amber = warningLight;
  static const amberDark = warningDark;
  static const warningBannerBg = warningContainerLight;
  static const warningBannerBorder = Color(0xFFFDE68A);
  static const warningBannerText = warningTextLight;
  static const selectionLight = Color(0xFFF1F5F9);
  static const selectionDark = surface2Dark;
  static const error = errorLight;
}

/// Spacing scale: 4 / 8 / 12 / 16 / 20 / 24 / 32 / 48
class AegisSpacing {
  static const double s4 = 4.0;
  static const double s8 = 8.0;
  static const double s12 = 12.0;
  static const double s16 = 16.0;
  static const double s20 = 20.0;
  static const double s24 = 24.0;
  static const double s32 = 32.0;
  static const double s48 = 48.0;

  // Semantic size aliases
  static const double xs = 4.0;
  static const double sm = 8.0;
  static const double md = 12.0;
  static const double lg = 16.0;
  static const double xl = 24.0;
  static const double xxl = 32.0;
  static const double huge = 48.0;
}

/// Exact Radius Hierarchy from Neo-Minimalism v2.0
class AegisRadii {
  static const pill = BorderRadius.all(Radius.circular(9999));
  static const dialog = BorderRadius.all(Radius.circular(28));
  static const hero = BorderRadius.all(Radius.circular(20));
  static const card = BorderRadius.all(Radius.circular(16));
  static const tile = BorderRadius.all(Radius.circular(12));
  static const nestedTile = tile;
  static const control = BorderRadius.all(Radius.circular(8));
}

/// The active palette, so widgets do not repeat light/dark choices.
class AegisPalette {
  const AegisPalette._(this.dark);
  final bool dark;

  Color _pick(Color darkColor, Color lightColor) =>
      dark ? darkColor : lightColor;

  Color get canvas => _pick(AegisColors.bgBaseDark, AegisColors.bgBaseLight);
  Color get surface =>
      _pick(AegisColors.surface1Dark, AegisColors.surface1Light);
  Color get raised =>
      _pick(AegisColors.surface2Dark, AegisColors.surface2Light);
  Color get strong =>
      _pick(AegisColors.surface3Dark, AegisColors.surface3Light);
  Color get border =>
      _pick(AegisColors.subtleBorderDark, AegisColors.subtleBorderLight);
  Color get text =>
      _pick(AegisColors.primaryTextDark, AegisColors.primaryTextLight);
  Color get muted =>
      _pick(AegisColors.secondaryTextDark, AegisColors.secondaryTextLight);
  Color get accent =>
      _pick(AegisColors.sunriseAccentDark, AegisColors.sunriseAccentLight);
  Color get success =>
      _pick(AegisColors.successDark, AegisColors.successTextLight);
  Color get successSoft => _pick(
    AegisColors.successContainerDark,
    AegisColors.successContainerLight,
  );
  Color get warning =>
      _pick(AegisColors.warningDark, AegisColors.warningTextLight);
  Color get warningSoft => _pick(
    AegisColors.warningContainerDark,
    AegisColors.warningContainerLight,
  );
  Color get danger => _pick(AegisColors.errorDark, AegisColors.errorLight);
  Color get dangerSoft =>
      _pick(AegisColors.errorContainerDark, AegisColors.errorContainerLight);
}

extension AegisContext on BuildContext {
  AegisPalette get palette =>
      AegisPalette._(Theme.of(this).brightness == Brightness.dark);
  TextTheme get text => Theme.of(this).textTheme;

  /// Zero when Windows animations are turned off.
  Duration motion([int milliseconds = 180]) =>
      MediaQuery.disableAnimationsOf(this)
      ? Duration.zero
      : Duration(milliseconds: milliseconds);
}

/// Theme generator for Light and Dark modes conforming to First Light & Neo-Minimalism v2.0.
ThemeData aegisTheme(Brightness brightness) {
  final dark = brightness == Brightness.dark;

  final canvas = dark ? AegisColors.bgBaseDark : AegisColors.bgBaseLight;
  final surface = dark ? AegisColors.surface1Dark : AegisColors.surface1Light;
  final surface2 = dark ? AegisColors.surface2Dark : AegisColors.surface2Light;
  final subtleBorder = dark
      ? AegisColors.subtleBorderDark
      : AegisColors.subtleBorderLight;
  final strongBorder = dark
      ? AegisColors.strongBorderDark
      : AegisColors.strongBorderLight;
  final primaryText = dark
      ? AegisColors.primaryTextDark
      : AegisColors.primaryTextLight;
  final secondaryText = dark
      ? AegisColors.secondaryTextDark
      : AegisColors.secondaryTextLight;
  final tertiaryText = dark
      ? AegisColors.tertiaryTextDark
      : AegisColors.tertiaryTextLight;
  final accent = dark
      ? AegisColors.sunriseAccentDark
      : AegisColors.sunriseAccentLight;
  final ctaBg = dark
      ? AegisColors.primaryCtaBgDark
      : AegisColors.primaryCtaBgLight;
  final ctaText = dark
      ? AegisColors.primaryCtaTextDark
      : AegisColors.primaryCtaTextLight;
  final success = dark ? AegisColors.successDark : AegisColors.successLight;
  final warning = dark ? AegisColors.warningDark : AegisColors.warningLight;
  final error = dark ? AegisColors.errorDark : AegisColors.errorLight;

  final scheme = ColorScheme(
    brightness: brightness,
    primary: accent,
    onPrimary: dark ? Colors.black : Colors.white,
    primaryContainer: dark
        ? AegisColors.surface2Dark
        : AegisColors.surface2Light,
    onPrimaryContainer: primaryText,
    secondary: secondaryText,
    onSecondary: surface,
    tertiary: warning,
    onTertiary: dark ? Colors.black : Colors.white,
    tertiaryContainer: dark
        ? AegisColors.warningContainerDark
        : AegisColors.warningContainerLight,
    onTertiaryContainer: warning,
    surface: surface,
    onSurface: primaryText,
    onSurfaceVariant: secondaryText,
    outline: subtleBorder,
    outlineVariant: strongBorder,
    error: error,
    onError: Colors.white,
    errorContainer: dark
        ? AegisColors.errorContainerDark
        : AegisColors.errorContainerLight,
    onErrorContainer: error,
  );

  return ThemeData(
    useMaterial3: true,
    brightness: brightness,
    colorScheme: scheme,
    fontFamily: 'Inter',
    scaffoldBackgroundColor: canvas,
    dividerColor: subtleBorder,
    dividerTheme: DividerThemeData(
      color: subtleBorder,
      thickness: 1,
      space: AegisSpacing.s24,
    ),
    visualDensity: VisualDensity.standard,
    cardTheme: CardThemeData(
      elevation: 0,
      margin: EdgeInsets.zero,
      color: surface,
      surfaceTintColor: Colors.transparent,
      shape: RoundedRectangleBorder(
        borderRadius: AegisRadii.card,
        side: BorderSide(color: subtleBorder, width: 1),
      ),
    ),
    textTheme: TextTheme(
      // Display: 56px, w300
      displayLarge: TextStyle(
        fontFamily: 'Inter',
        fontSize: 56,
        fontWeight: FontWeight.w300,
        letterSpacing: -1.0,
        color: primaryText,
        fontFeatures: const [FontFeature.tabularFigures()],
      ),
      // Page heading: 32px, w700
      headlineLarge: TextStyle(
        fontFamily: 'Inter',
        fontSize: 27,
        fontWeight: FontWeight.w700,
        letterSpacing: -0.5,
        color: primaryText,
      ),
      // Section heading: 24px, w700
      headlineMedium: TextStyle(
        fontFamily: 'Inter',
        fontSize: 24,
        fontWeight: FontWeight.w700,
        letterSpacing: -0.4,
        color: primaryText,
      ),
      // Card heading: 18px, w600
      titleLarge: TextStyle(
        fontFamily: 'Inter',
        fontSize: 18,
        fontWeight: FontWeight.w600,
        letterSpacing: -0.2,
        color: primaryText,
      ),
      // Primary interactive body: 15px, w500
      titleMedium: TextStyle(
        fontFamily: 'Inter',
        fontSize: 15,
        fontWeight: FontWeight.w500,
        letterSpacing: -0.1,
        color: primaryText,
      ),
      // Heading Small (Dialog headers): 20px, w600
      headlineSmall: TextStyle(
        fontFamily: 'Inter',
        fontSize: 20,
        fontWeight: FontWeight.w600,
        letterSpacing: -0.3,
        color: primaryText,
      ),
      // Body: 13.5px, w400
      bodyMedium: TextStyle(
        fontFamily: 'Inter',
        fontSize: 13.5,
        height: 1.45,
        letterSpacing: 0,
        fontWeight: FontWeight.w400,
        color: primaryText,
        fontFeatures: const [FontFeature.tabularFigures()],
      ),
      // Supporting label: 12.5px, w500
      bodySmall: TextStyle(
        fontFamily: 'Inter',
        fontSize: 12.5,
        height: 1.4,
        letterSpacing: 0,
        fontWeight: FontWeight.w500,
        color: secondaryText,
        fontFeatures: const [FontFeature.tabularFigures()],
      ),
      // Metadata / Overline: 12px minimum floor, w600
      labelSmall: TextStyle(
        fontFamily: 'Inter',
        fontSize: 12.0,
        height: 1.35,
        fontWeight: FontWeight.w600,
        letterSpacing: 0.5,
        color: tertiaryText,
        fontFeatures: const [FontFeature.tabularFigures()],
      ),
      // Action / Button label: 14px, w500
      labelLarge: TextStyle(
        fontFamily: 'Inter',
        fontSize: 14,
        letterSpacing: 0,
        fontWeight: FontWeight.w500,
        color: primaryText,
      ),
    ),
    inputDecorationTheme: InputDecorationTheme(
      isDense: true,
      filled: true,
      fillColor: surface2,
      contentPadding: const EdgeInsets.symmetric(horizontal: 14, vertical: 12),
      hintStyle: TextStyle(
        fontFamily: 'Inter',
        fontSize: 13.5,
        letterSpacing: 0,
        color: tertiaryText,
      ),
      border: OutlineInputBorder(
        borderRadius: AegisRadii.control,
        borderSide: BorderSide(color: subtleBorder),
      ),
      disabledBorder: OutlineInputBorder(
        borderRadius: AegisRadii.control,
        borderSide: BorderSide(color: subtleBorder),
      ),
      enabledBorder: OutlineInputBorder(
        borderRadius: AegisRadii.control,
        borderSide: BorderSide(color: subtleBorder),
      ),
      focusedBorder: OutlineInputBorder(
        borderRadius: AegisRadii.control,
        borderSide: BorderSide(color: accent, width: 1.5),
      ),
    ),
    switchTheme: SwitchThemeData(
      thumbColor: WidgetStateProperty.resolveWith((states) {
        if (states.contains(WidgetState.selected)) {
          return Colors.white;
        }
        return dark
            ? AegisColors.secondaryTextDark
            : AegisColors.secondaryTextLight;
      }),
      trackColor: WidgetStateProperty.resolveWith((states) {
        if (states.contains(WidgetState.selected)) {
          return success;
        }
        return dark ? AegisColors.surface3Dark : AegisColors.surface3Light;
      }),
      thumbIcon: const WidgetStatePropertyAll(null),
      trackOutlineColor: WidgetStateProperty.resolveWith(
        (states) => states.contains(WidgetState.selected)
            ? Colors.transparent
            : subtleBorder,
      ),
    ),
    segmentedButtonTheme: SegmentedButtonThemeData(
      style: ButtonStyle(
        shape: const WidgetStatePropertyAll(StadiumBorder()),
        side: WidgetStatePropertyAll(BorderSide(color: subtleBorder)),
        backgroundColor: WidgetStateProperty.resolveWith((states) {
          if (states.contains(WidgetState.selected)) {
            return dark ? AegisColors.surface3Dark : AegisColors.surface3Light;
          }
          return Colors.transparent;
        }),
        textStyle: const WidgetStatePropertyAll(
          TextStyle(
            fontFamily: 'Inter',
            fontSize: 13,
            fontWeight: FontWeight.w500,
          ),
        ),
      ),
    ),
    dataTableTheme: DataTableThemeData(
      headingRowColor: WidgetStatePropertyAll(
        dark ? AegisColors.surface2Dark : AegisColors.surface2Light,
      ),
      headingTextStyle: TextStyle(
        fontFamily: 'Inter',
        fontSize: 12,
        fontWeight: FontWeight.w600,
        color: secondaryText,
        letterSpacing: 0.3,
      ),
      dataTextStyle: TextStyle(
        fontFamily: 'Inter',
        fontSize: 13.5,
        color: primaryText,
        fontFeatures: const [FontFeature.tabularFigures()],
      ),
      dividerThickness: 1,
      dataRowMinHeight: 48,
      dataRowMaxHeight: 56,
    ),
    filledButtonTheme: FilledButtonThemeData(
      style: FilledButton.styleFrom(
        backgroundColor: ctaBg,
        foregroundColor: ctaText,
        elevation: 0,
        minimumSize: const Size(48, 40),
        padding: const EdgeInsets.symmetric(horizontal: 20, vertical: 10),
        shape: const StadiumBorder(), // Full pill radius
        textStyle: const TextStyle(
          fontFamily: 'Inter',
          fontSize: 14,
          fontWeight: FontWeight.w600,
        ),
      ),
    ),
    outlinedButtonTheme: OutlinedButtonThemeData(
      style: OutlinedButton.styleFrom(
        foregroundColor: primaryText,
        side: BorderSide(color: subtleBorder),
        minimumSize: const Size(48, 40),
        padding: const EdgeInsets.symmetric(horizontal: 18, vertical: 10),
        shape: const StadiumBorder(),
        textStyle: const TextStyle(
          fontFamily: 'Inter',
          fontSize: 14,
          fontWeight: FontWeight.w500,
        ),
      ),
    ),
    textButtonTheme: TextButtonThemeData(
      style: TextButton.styleFrom(
        shape: const StadiumBorder(),
        foregroundColor: primaryText,
        padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 10),
        textStyle: const TextStyle(
          fontFamily: 'Inter',
          fontSize: 14,
          fontWeight: FontWeight.w500,
        ),
      ),
    ),
    chipTheme: ChipThemeData(
      side: BorderSide(color: subtleBorder),
      shape: const StadiumBorder(),
      showCheckmark: false,
      labelStyle: TextStyle(
        fontFamily: 'Inter',
        fontSize: 12.5,
        fontWeight: FontWeight.w500,
        color: primaryText,
      ),
      selectedColor: dark
          ? AegisColors.surface3Dark
          : AegisColors.surface3Light,
      backgroundColor: surface,
    ),
    dialogTheme: DialogThemeData(
      elevation: 0,
      backgroundColor: surface,
      shape: RoundedRectangleBorder(
        borderRadius: AegisRadii.hero,
        side: BorderSide(color: subtleBorder),
      ),
    ),
    snackBarTheme: SnackBarThemeData(
      behavior: SnackBarBehavior.floating,
      backgroundColor: dark
          ? AegisColors.surface2Dark
          : AegisColors.surface1Light,
      contentTextStyle: TextStyle(
        fontFamily: 'Inter',
        fontSize: 13.5,
        color: primaryText,
      ),
      shape: RoundedRectangleBorder(
        borderRadius: AegisRadii.tile,
        side: BorderSide(color: subtleBorder),
      ),
    ),
    tooltipTheme: TooltipThemeData(
      waitDuration: const Duration(milliseconds: 350),
      decoration: BoxDecoration(
        color: dark ? AegisColors.surface3Dark : AegisColors.primaryTextLight,
        borderRadius: AegisRadii.control,
      ),
      textStyle: TextStyle(
        fontFamily: 'Inter',
        fontSize: 12,
        color: dark ? AegisColors.primaryTextDark : Colors.white,
      ),
    ),
    textSelectionTheme: TextSelectionThemeData(
      cursorColor: accent,
      selectionColor: accent.withValues(alpha: 0.28),
      selectionHandleColor: accent,
    ),
    scrollbarTheme: ScrollbarThemeData(
      thickness: const WidgetStatePropertyAll(8),
      radius: const Radius.circular(8),
      thumbColor: WidgetStatePropertyAll(strongBorder),
    ),
    focusColor: accent.withValues(alpha: 0.16),
    hoverColor: primaryText.withValues(alpha: 0.05),
    splashFactory: NoSplash.splashFactory,
  );
}
