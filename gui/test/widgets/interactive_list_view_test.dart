import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nordvpn/service_locator.dart';
import 'package:nordvpn/widgets/interactive_list_view.dart';
import 'package:shared_preferences_platform_interface/shared_preferences_async_platform_interface.dart';

import '../utils/fake_shared_preferences.dart';
import '../utils/test_helpers.dart';

void main() {
  const noResultsText = "No results";

  setUpAll(() async {
    SharedPreferencesAsyncPlatform.instance = FakeSharedPreferencesAsync();
    await initServiceLocator();
  });

  InteractiveListView listView() => InteractiveListView(
    searchHintText: "Search servers",
    items: const ["Poland", "Germany"],
    itemBuilder: (_, item) => Text(item as String),
    filter: (query, items) => items
        .where((i) => (i as String).toLowerCase().contains(query.toLowerCase()))
        .toList(),
    noResultsFoundWidget: const Text(noResultsText),
    showEmptyListAtStartup: false,
    beginSearchAfter: 2,
  );

  Finder searchField() => find.byType(TextField);

  Finder clearButton(WidgetTester tester) => find.ancestor(
    of: tester.findSvgWithPath("close_16px.svg"),
    matching: find.byType(IconButton),
  );

  testWidgets("clear button shows only when the field has input", (
    tester,
  ) async {
    await tester.setupWidgetTest(listView());
    expect(clearButton(tester), findsNothing);

    await tester.enterText(searchField(), "Po");
    await tester.pump();
    expect(clearButton(tester), findsOne);

    await tester.tap(clearButton(tester));
    await tester.pump();
    expect(tester.widget<TextField>(searchField()).controller!.text, isEmpty);
    expect(clearButton(tester), findsNothing);
  });

  testWidgets("Escape clears a non-empty query and keeps focus", (
    tester,
  ) async {
    await tester.setupWidgetTest(listView());
    await tester.enterText(searchField(), "Po");
    await tester.pump();

    await tester.sendKeyEvent(LogicalKeyboardKey.escape);
    await tester.pump();

    final field = tester.widget<TextField>(searchField());
    expect(field.controller!.text, isEmpty);
    expect(field.focusNode!.hasPrimaryFocus, isTrue);
  });
}
