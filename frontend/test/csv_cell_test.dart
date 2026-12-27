import 'package:aegis_desktop/features/rules/rules_page.dart';
import 'package:flutter_test/flutter_test.dart';

void main() {
  test('an exported note cannot run as a spreadsheet formula', () {
    for (final note in ['=1+1', '+1', '-1', '@SUM(A1)', '\t=1']) {
      expect(csvCell(note), "'$note");
    }
    expect(csvCell('for work'), 'for work');
  });
}
