/**
 * Object-row weigh Draft shape helpers for map-table UI.
 * Commit-prep twins (filterFilled / flatten) live in Go; this module only renders.
 */

import { orderProperties, type SchemaDefinition } from '@sjsf/form/core';

function isPlainObject(value: unknown): value is Record<string, unknown> {
	return value !== null && typeof value === 'object' && !Array.isArray(value);
}

/**
 * Absent for empty→empty bind churn: undefined | null both mean omit/skip
 * (neither is Domain unset via Commit). `""` is a real value.
 */
export function isQuietEmptyCell(value: unknown): boolean {
	return value === undefined || value === null;
}

/** Columns of a map-table, in the row uiSchema's `ui:options.order`. */
export function objectRowMapColumnKeys(rowProperties: unknown, rowUiSchema: unknown): string[] {
	if (!isPlainObject(rowProperties)) return [];
	const options = isPlainObject(rowUiSchema) ? rowUiSchema['ui:options'] : undefined;
	const order = isPlainObject(options) ? options.order : undefined;
	return orderProperties(
		rowProperties as Record<string, SchemaDefinition>,
		Array.isArray(order) ? order : undefined
	);
}

/**
 * Merge one column into an object-row cell map; empty clears the column.
 * Returns undefined when the row has no remaining keys (drop from parent map).
 */
export function writeObjectRowMapCell(
	row: Record<string, unknown>,
	column: string,
	cell: unknown
): Record<string, unknown> | undefined {
	const next = { ...row };
	if (cell === undefined || cell === null || cell === '') {
		delete next[column];
	} else {
		next[column] = cell;
	}
	return Object.keys(next).length === 0 ? undefined : next;
}
