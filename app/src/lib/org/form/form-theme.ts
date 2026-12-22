import { useDatePickerForDateFormat } from '@sjsf/form/fields/extra-widgets/date-picker';
import { overrideByRecord } from '@sjsf/form/lib/resolver';
import { theme as shadcnTheme } from '@sjsf/shadcn4-theme';
// compat resolver maps string enums → enumField and unique enum arrays → multiEnumField;
// each include registers the component.
import '@sjsf/form/fields/extra/enum-include';
import '@sjsf/form/fields/extra/multi-enum-include';
import '@sjsf/form/fields/extra/boolean-select-include';
import '#lib/shadcn/extra-widgets.js';
import { authoredFieldThemeOverrides } from './authored-field-registry.js';
import CheckboxOnlyField from './checkbox-only-field.svelte';
import CompactArrayItemField from './compact-array-item-field.svelte';
import DerivedLeafField from './derived-leaf-field.svelte';
import FormThemeButton from './form-theme-button.svelte';
import FormThemeSubmitButton from './form-theme-submit-button.svelte';
import MapTableField from './map-table-field.svelte';
import DataReportField from './data-report-field.svelte';
import FileUploadField from './file-upload-field.svelte';
import PassportInputField from './passport-input-field.svelte';
import ReadonlyField from './readonly-field.svelte';
import HiddenField from './hidden-field.svelte';
import RadioTilesWidget from './radio-tiles-widget.svelte';
import MultiChoiceField from './multi-choice-field.svelte';
import OrgFormLayout from './org-form-layout.svelte';

// override (not extend): base shadcn already defines `button`; extend would never win.
// dataReport / readonly / fileUpload / multiEnum / compactArrayItem / hidden / radioTilesWidget are not
// AUTHORED_FIELD_REGISTRY — register beside button (authoredFieldThemeOverrides drops unknown keys).
// layout: own object-properties (plain div); FieldGroup flex fights form-cols.
// submitButton: Check icon for TaskForm primary submit (array Add stays on `button`).
const withAuthored = overrideByRecord(shadcnTheme, {
	...authoredFieldThemeOverrides({
		mapTableField: MapTableField,
		derivedLeafField: DerivedLeafField,
		checkboxOnlyField: CheckboxOnlyField
	}),
	dataReportField: DataReportField,
	readonlyField: ReadonlyField,
	passportInputField: PassportInputField,
	fileUploadField: FileUploadField,
	hiddenField: HiddenField,
	multiEnumField: MultiChoiceField,
	compactArrayItemField: CompactArrayItemField,
	radioTilesWidget: RadioTilesWidget,
	button: FormThemeButton,
	submitButton: FormThemeSubmitButton,
	layout: OrgFormLayout
});

export const theme = useDatePickerForDateFormat(withAuthored);
