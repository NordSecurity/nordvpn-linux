// ignore_for_file: annotate_overrides

import 'package:flutter/material.dart';
import 'package:theme_tailor_annotation/theme_tailor_annotation.dart';

part 'dropdown_theme.tailor.dart';

@tailorMixin
final class DropdownTheme extends ThemeExtension<DropdownTheme>
    with _$DropdownThemeTailorMixin {
  final Color color;
  final Color disabledColor;
  final BorderRadius borderRadius;
  final Color borderColor;
  final Color disabledBorderColor;
  final Color focusBorderColor;
  final Color errorBorderColor;
  final double borderWidth;
  final double height;
  final EdgeInsetsGeometry padding;
  final double spacing;
  final double iconSize;
  final TextStyle textStyle;
  final TextStyle disabledTextStyle;
  final double menuOffset;
  final ButtonStyle itemStyle;
  final MenuStyle menuStyle;

  DropdownTheme({
    required this.color,
    required this.disabledColor,
    required this.borderRadius,
    required this.borderColor,
    required this.disabledBorderColor,
    required this.focusBorderColor,
    required this.errorBorderColor,
    required this.borderWidth,
    required this.height,
    required this.padding,
    required this.spacing,
    required this.iconSize,
    required this.textStyle,
    required this.disabledTextStyle,
    required this.menuOffset,
    required this.itemStyle,
    required this.menuStyle,
  });
}
