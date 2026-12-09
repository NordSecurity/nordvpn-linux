import 'package:flutter/material.dart';
import 'package:theme_tailor_annotation/theme_tailor_annotation.dart';

part 'app_navigation_bar_theme.tailor.dart';

@tailorMixin
final class AppNavigationBarTheme extends ThemeExtension<AppNavigationBarTheme>
    with _$AppNavigationBarThemeTailorMixin {
  @override
  final Color railBg;

  @override
  final double railWidth;

  @override
  final double containerWidth;

  @override
  final double containerHeight;

  @override
  final double betweenIconsGap;

  @override
  final double iconsPaddingTop;

  @override
  final double defaultIconSize;

  @override
  final double activeIconSize;

  @override
  final BorderRadius radius;

  @override
  final Color selectedItemBg;

  @override
  final Color iconColor;

  @override
  final Color indicatorColor;

  AppNavigationBarTheme({
    required this.railBg,
    required this.railWidth,
    required this.containerWidth,
    required this.containerHeight,
    required this.betweenIconsGap,
    required this.iconsPaddingTop,
    required this.defaultIconSize,
    required this.activeIconSize,
    required this.radius,
    required this.selectedItemBg,
    required this.iconColor,
    required this.indicatorColor,
  });
}
