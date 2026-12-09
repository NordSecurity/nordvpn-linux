// coverage:ignore-file
// GENERATED CODE - DO NOT MODIFY BY HAND
// ignore_for_file: type=lint
// ignore_for_file: unused_element, deprecated_member_use, deprecated_member_use_from_same_package, use_function_type_syntax_for_parameters, unnecessary_const, avoid_init_to_null, invalid_override_different_default_values_named, prefer_expression_function_bodies, annotate_overrides, invalid_annotation_target, unnecessary_question_mark

part of 'dropdown_theme.dart';

// **************************************************************************
// TailorAnnotationsGenerator
// **************************************************************************

mixin _$DropdownThemeTailorMixin on ThemeExtension<DropdownTheme> {
  Color get color;
  Color get disabledColor;
  BorderRadius get borderRadius;
  Color get borderColor;
  Color get disabledBorderColor;
  Color get focusBorderColor;
  Color get errorBorderColor;
  double get borderWidth;
  double get height;
  EdgeInsetsGeometry get padding;
  double get spacing;
  double get iconSize;
  TextStyle get textStyle;
  TextStyle get disabledTextStyle;
  double get menuOffset;
  ButtonStyle get itemStyle;
  MenuStyle get menuStyle;

  @override
  DropdownTheme copyWith({
    Color? color,
    Color? disabledColor,
    BorderRadius? borderRadius,
    Color? borderColor,
    Color? disabledBorderColor,
    Color? focusBorderColor,
    Color? errorBorderColor,
    double? borderWidth,
    double? height,
    EdgeInsetsGeometry? padding,
    double? spacing,
    double? iconSize,
    TextStyle? textStyle,
    TextStyle? disabledTextStyle,
    double? menuOffset,
    ButtonStyle? itemStyle,
    MenuStyle? menuStyle,
  }) {
    return DropdownTheme(
      color: color ?? this.color,
      disabledColor: disabledColor ?? this.disabledColor,
      borderRadius: borderRadius ?? this.borderRadius,
      borderColor: borderColor ?? this.borderColor,
      disabledBorderColor: disabledBorderColor ?? this.disabledBorderColor,
      focusBorderColor: focusBorderColor ?? this.focusBorderColor,
      errorBorderColor: errorBorderColor ?? this.errorBorderColor,
      borderWidth: borderWidth ?? this.borderWidth,
      height: height ?? this.height,
      padding: padding ?? this.padding,
      spacing: spacing ?? this.spacing,
      iconSize: iconSize ?? this.iconSize,
      textStyle: textStyle ?? this.textStyle,
      disabledTextStyle: disabledTextStyle ?? this.disabledTextStyle,
      menuOffset: menuOffset ?? this.menuOffset,
      itemStyle: itemStyle ?? this.itemStyle,
      menuStyle: menuStyle ?? this.menuStyle,
    );
  }

  @override
  DropdownTheme lerp(covariant ThemeExtension<DropdownTheme>? other, double t) {
    if (other is! DropdownTheme) return this as DropdownTheme;
    return DropdownTheme(
      color: Color.lerp(color, other.color, t)!,
      disabledColor: Color.lerp(disabledColor, other.disabledColor, t)!,
      borderRadius: t < 0.5 ? borderRadius : other.borderRadius,
      borderColor: Color.lerp(borderColor, other.borderColor, t)!,
      disabledBorderColor: Color.lerp(
        disabledBorderColor,
        other.disabledBorderColor,
        t,
      )!,
      focusBorderColor: Color.lerp(
        focusBorderColor,
        other.focusBorderColor,
        t,
      )!,
      errorBorderColor: Color.lerp(
        errorBorderColor,
        other.errorBorderColor,
        t,
      )!,
      borderWidth: t < 0.5 ? borderWidth : other.borderWidth,
      height: t < 0.5 ? height : other.height,
      padding: t < 0.5 ? padding : other.padding,
      spacing: t < 0.5 ? spacing : other.spacing,
      iconSize: t < 0.5 ? iconSize : other.iconSize,
      textStyle: TextStyle.lerp(textStyle, other.textStyle, t)!,
      disabledTextStyle: TextStyle.lerp(
        disabledTextStyle,
        other.disabledTextStyle,
        t,
      )!,
      menuOffset: t < 0.5 ? menuOffset : other.menuOffset,
      itemStyle: t < 0.5 ? itemStyle : other.itemStyle,
      menuStyle: t < 0.5 ? menuStyle : other.menuStyle,
    );
  }

  @override
  bool operator ==(Object other) {
    return identical(this, other) ||
        (other.runtimeType == runtimeType &&
            other is DropdownTheme &&
            const DeepCollectionEquality().equals(color, other.color) &&
            const DeepCollectionEquality().equals(
              disabledColor,
              other.disabledColor,
            ) &&
            const DeepCollectionEquality().equals(
              borderRadius,
              other.borderRadius,
            ) &&
            const DeepCollectionEquality().equals(
              borderColor,
              other.borderColor,
            ) &&
            const DeepCollectionEquality().equals(
              disabledBorderColor,
              other.disabledBorderColor,
            ) &&
            const DeepCollectionEquality().equals(
              focusBorderColor,
              other.focusBorderColor,
            ) &&
            const DeepCollectionEquality().equals(
              errorBorderColor,
              other.errorBorderColor,
            ) &&
            const DeepCollectionEquality().equals(
              borderWidth,
              other.borderWidth,
            ) &&
            const DeepCollectionEquality().equals(height, other.height) &&
            const DeepCollectionEquality().equals(padding, other.padding) &&
            const DeepCollectionEquality().equals(spacing, other.spacing) &&
            const DeepCollectionEquality().equals(iconSize, other.iconSize) &&
            const DeepCollectionEquality().equals(textStyle, other.textStyle) &&
            const DeepCollectionEquality().equals(
              disabledTextStyle,
              other.disabledTextStyle,
            ) &&
            const DeepCollectionEquality().equals(
              menuOffset,
              other.menuOffset,
            ) &&
            const DeepCollectionEquality().equals(itemStyle, other.itemStyle) &&
            const DeepCollectionEquality().equals(menuStyle, other.menuStyle));
  }

  @override
  int get hashCode {
    return Object.hash(
      runtimeType.hashCode,
      const DeepCollectionEquality().hash(color),
      const DeepCollectionEquality().hash(disabledColor),
      const DeepCollectionEquality().hash(borderRadius),
      const DeepCollectionEquality().hash(borderColor),
      const DeepCollectionEquality().hash(disabledBorderColor),
      const DeepCollectionEquality().hash(focusBorderColor),
      const DeepCollectionEquality().hash(errorBorderColor),
      const DeepCollectionEquality().hash(borderWidth),
      const DeepCollectionEquality().hash(height),
      const DeepCollectionEquality().hash(padding),
      const DeepCollectionEquality().hash(spacing),
      const DeepCollectionEquality().hash(iconSize),
      const DeepCollectionEquality().hash(textStyle),
      const DeepCollectionEquality().hash(disabledTextStyle),
      const DeepCollectionEquality().hash(menuOffset),
      const DeepCollectionEquality().hash(itemStyle),
      const DeepCollectionEquality().hash(menuStyle),
    );
  }
}

extension DropdownThemeBuildContextProps on BuildContext {
  DropdownTheme get dropdownTheme => Theme.of(this).extension<DropdownTheme>()!;
  Color get color => dropdownTheme.color;
  Color get disabledColor => dropdownTheme.disabledColor;
  BorderRadius get borderRadius => dropdownTheme.borderRadius;
  Color get borderColor => dropdownTheme.borderColor;
  Color get disabledBorderColor => dropdownTheme.disabledBorderColor;
  Color get focusBorderColor => dropdownTheme.focusBorderColor;
  Color get errorBorderColor => dropdownTheme.errorBorderColor;
  double get borderWidth => dropdownTheme.borderWidth;
  double get height => dropdownTheme.height;
  EdgeInsetsGeometry get padding => dropdownTheme.padding;
  double get spacing => dropdownTheme.spacing;
  double get iconSize => dropdownTheme.iconSize;
  TextStyle get textStyle => dropdownTheme.textStyle;
  TextStyle get disabledTextStyle => dropdownTheme.disabledTextStyle;
  double get menuOffset => dropdownTheme.menuOffset;
  ButtonStyle get itemStyle => dropdownTheme.itemStyle;
  MenuStyle get menuStyle => dropdownTheme.menuStyle;
}
