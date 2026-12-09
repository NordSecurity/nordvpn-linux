// coverage:ignore-file
// GENERATED CODE - DO NOT MODIFY BY HAND
// ignore_for_file: type=lint
// ignore_for_file: unused_element, deprecated_member_use, deprecated_member_use_from_same_package, use_function_type_syntax_for_parameters, unnecessary_const, avoid_init_to_null, invalid_override_different_default_values_named, prefer_expression_function_bodies, annotate_overrides, invalid_annotation_target, unnecessary_question_mark

part of 'interactive_list_view_theme.dart';

// **************************************************************************
// TailorAnnotationsGenerator
// **************************************************************************

mixin _$InteractiveListViewThemeTailorMixin
    on ThemeExtension<InteractiveListViewTheme> {
  BorderRadius get borderRadius;
  Color get borderColor;
  Color get focusBorderColor;
  Color get errorBorderColor;
  double get borderWidth;
  double get verticalSpaceSmall;
  EdgeInsets get contentPadding;
  TextStyle get textStyle;
  double get clearButtonSize;
  double get clearButtonEndPadding;
  double get clearButtonGap;
  double get leadingWidgetSize;
  double get leadingWidgetGap;

  @override
  InteractiveListViewTheme copyWith({
    BorderRadius? borderRadius,
    Color? borderColor,
    Color? focusBorderColor,
    Color? errorBorderColor,
    double? borderWidth,
    double? verticalSpaceSmall,
    EdgeInsets? contentPadding,
    TextStyle? textStyle,
    double? clearButtonSize,
    double? clearButtonEndPadding,
    double? clearButtonGap,
    double? leadingWidgetSize,
    double? leadingWidgetGap,
  }) {
    return InteractiveListViewTheme(
      borderRadius: borderRadius ?? this.borderRadius,
      borderColor: borderColor ?? this.borderColor,
      focusBorderColor: focusBorderColor ?? this.focusBorderColor,
      errorBorderColor: errorBorderColor ?? this.errorBorderColor,
      borderWidth: borderWidth ?? this.borderWidth,
      verticalSpaceSmall: verticalSpaceSmall ?? this.verticalSpaceSmall,
      contentPadding: contentPadding ?? this.contentPadding,
      textStyle: textStyle ?? this.textStyle,
      clearButtonSize: clearButtonSize ?? this.clearButtonSize,
      clearButtonEndPadding:
          clearButtonEndPadding ?? this.clearButtonEndPadding,
      clearButtonGap: clearButtonGap ?? this.clearButtonGap,
      leadingWidgetSize: leadingWidgetSize ?? this.leadingWidgetSize,
      leadingWidgetGap: leadingWidgetGap ?? this.leadingWidgetGap,
    );
  }

  @override
  InteractiveListViewTheme lerp(
    covariant ThemeExtension<InteractiveListViewTheme>? other,
    double t,
  ) {
    if (other is! InteractiveListViewTheme)
      return this as InteractiveListViewTheme;
    return InteractiveListViewTheme(
      borderRadius: t < 0.5 ? borderRadius : other.borderRadius,
      borderColor: Color.lerp(borderColor, other.borderColor, t)!,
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
      verticalSpaceSmall: t < 0.5
          ? verticalSpaceSmall
          : other.verticalSpaceSmall,
      contentPadding: t < 0.5 ? contentPadding : other.contentPadding,
      textStyle: TextStyle.lerp(textStyle, other.textStyle, t)!,
      clearButtonSize: t < 0.5 ? clearButtonSize : other.clearButtonSize,
      clearButtonEndPadding: t < 0.5
          ? clearButtonEndPadding
          : other.clearButtonEndPadding,
      clearButtonGap: t < 0.5 ? clearButtonGap : other.clearButtonGap,
      leadingWidgetSize: t < 0.5 ? leadingWidgetSize : other.leadingWidgetSize,
      leadingWidgetGap: t < 0.5 ? leadingWidgetGap : other.leadingWidgetGap,
    );
  }

  @override
  bool operator ==(Object other) {
    return identical(this, other) ||
        (other.runtimeType == runtimeType &&
            other is InteractiveListViewTheme &&
            const DeepCollectionEquality().equals(
              borderRadius,
              other.borderRadius,
            ) &&
            const DeepCollectionEquality().equals(
              borderColor,
              other.borderColor,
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
            const DeepCollectionEquality().equals(
              verticalSpaceSmall,
              other.verticalSpaceSmall,
            ) &&
            const DeepCollectionEquality().equals(
              contentPadding,
              other.contentPadding,
            ) &&
            const DeepCollectionEquality().equals(textStyle, other.textStyle) &&
            const DeepCollectionEquality().equals(
              clearButtonSize,
              other.clearButtonSize,
            ) &&
            const DeepCollectionEquality().equals(
              clearButtonEndPadding,
              other.clearButtonEndPadding,
            ) &&
            const DeepCollectionEquality().equals(
              clearButtonGap,
              other.clearButtonGap,
            ) &&
            const DeepCollectionEquality().equals(
              leadingWidgetSize,
              other.leadingWidgetSize,
            ) &&
            const DeepCollectionEquality().equals(
              leadingWidgetGap,
              other.leadingWidgetGap,
            ));
  }

  @override
  int get hashCode {
    return Object.hash(
      runtimeType.hashCode,
      const DeepCollectionEquality().hash(borderRadius),
      const DeepCollectionEquality().hash(borderColor),
      const DeepCollectionEquality().hash(focusBorderColor),
      const DeepCollectionEquality().hash(errorBorderColor),
      const DeepCollectionEquality().hash(borderWidth),
      const DeepCollectionEquality().hash(verticalSpaceSmall),
      const DeepCollectionEquality().hash(contentPadding),
      const DeepCollectionEquality().hash(textStyle),
      const DeepCollectionEquality().hash(clearButtonSize),
      const DeepCollectionEquality().hash(clearButtonEndPadding),
      const DeepCollectionEquality().hash(clearButtonGap),
      const DeepCollectionEquality().hash(leadingWidgetSize),
      const DeepCollectionEquality().hash(leadingWidgetGap),
    );
  }
}

extension InteractiveListViewThemeBuildContextProps on BuildContext {
  InteractiveListViewTheme get interactiveListViewTheme =>
      Theme.of(this).extension<InteractiveListViewTheme>()!;
  BorderRadius get borderRadius => interactiveListViewTheme.borderRadius;
  Color get borderColor => interactiveListViewTheme.borderColor;
  Color get focusBorderColor => interactiveListViewTheme.focusBorderColor;
  Color get errorBorderColor => interactiveListViewTheme.errorBorderColor;
  double get borderWidth => interactiveListViewTheme.borderWidth;
  double get verticalSpaceSmall => interactiveListViewTheme.verticalSpaceSmall;
  EdgeInsets get contentPadding => interactiveListViewTheme.contentPadding;
  TextStyle get textStyle => interactiveListViewTheme.textStyle;
  double get clearButtonSize => interactiveListViewTheme.clearButtonSize;
  double get clearButtonEndPadding =>
      interactiveListViewTheme.clearButtonEndPadding;
  double get clearButtonGap => interactiveListViewTheme.clearButtonGap;
  double get leadingWidgetSize => interactiveListViewTheme.leadingWidgetSize;
  double get leadingWidgetGap => interactiveListViewTheme.leadingWidgetGap;
}
