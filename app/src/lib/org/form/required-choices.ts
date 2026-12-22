import type { Schema, UiSchemaRoot } from '@sjsf/form';
import { isSchemaOfConstantValue } from '@sjsf/form/core';

/**
 * A checkbox nobody touched holds no value, so a required one could never say
 * "no". Without an authored control it becomes a Yes / No choice with nothing
 * chosen; an authored on/off control keeps its look and starts off.
 *
 * A required list starts empty, not missing, so a multi-choice nobody touched
 * would pass as answered: it needs at least one of its options. The library also
 * fills in an optional object, and there the empty list must not hold the form.
 */

type Node = Record<string, unknown>;

function isNode(value: unknown): value is Node {
	return value !== null && typeof value === 'object' && !Array.isArray(value);
}

export function isMultiChoice(schema: Schema | Node): boolean {
	const { type, uniqueItems, items } = schema;
	if (type !== 'array' || uniqueItems !== true || !isNode(items)) return false;
	const titled = items.oneOf ?? items.anyOf;
	return (
		Array.isArray(items.enum) ||
		(Array.isArray(titled) &&
			titled.every((option) => isNode(option) && isSchemaOfConstantValue(option)))
	);
}

function control(ui: Node): 'none' | 'onOff' | 'other' {
	const components = isNode(ui['ui:components']) ? ui['ui:components'] : {};
	const field = ui['ui:field'] ?? components.booleanField;
	const widget = components.checkboxWidget;
	if (
		field === 'checkbox-only' ||
		field === 'checkboxOnlyField' ||
		widget === 'switchWidget' ||
		widget === 'checkboxWidget'
	) {
		return 'onOff';
	}
	return field === undefined && widget === undefined ? 'none' : 'other';
}

function rewrite(
	schema: unknown,
	ui: unknown,
	required: boolean,
	/** Whether every property on the way here is required, counted from the form or the list row. */
	pathRequired: boolean
): { schema: unknown; ui: unknown } {
	if (!isNode(schema)) return { schema, ui };
	const uiNode = isNode(ui) ? ui : {};

	if (schema.type === 'boolean') {
		if (!required || schema.default !== undefined) return { schema, ui };
		const kind = control(uiNode);
		if (kind === 'onOff') return { schema: { ...schema, default: false }, ui };
		if (kind === 'other') return { schema, ui };
		const components = isNode(uiNode['ui:components']) ? uiNode['ui:components'] : {};
		return {
			schema,
			ui: {
				...uiNode,
				'ui:components': {
					...components,
					booleanField: 'booleanSelectField',
					selectWidget: 'radioWidget'
				}
			}
		};
	}

	if (isMultiChoice(schema)) {
		if (!required || !pathRequired || schema.minItems !== undefined) return { schema, ui };
		return { schema: { ...schema, minItems: 1 }, ui };
	}

	let nextSchema = schema;
	let nextUi = uiNode;
	if (isNode(schema.properties)) {
		const needed = Array.isArray(schema.required) ? schema.required : [];
		for (const [key, child] of Object.entries(schema.properties)) {
			const isNeeded = needed.includes(key);
			const next = rewrite(child, uiNode[key], isNeeded, pathRequired && isNeeded);
			if (next.schema !== child) {
				nextSchema = {
					...nextSchema,
					properties: { ...(nextSchema.properties as Node), [key]: next.schema }
				};
			}
			if (next.ui !== uiNode[key]) nextUi = { ...nextUi, [key]: next.ui };
		}
	}
	if (isNode(schema.items)) {
		const next = rewrite(schema.items, uiNode.items, false, true);
		if (next.schema !== schema.items) nextSchema = { ...nextSchema, items: next.schema };
		if (next.ui !== uiNode.items) nextUi = { ...nextUi, items: next.ui };
	}
	return { schema: nextSchema, ui: nextUi === uiNode ? ui : nextUi };
}

export function askRequiredChoices(
	schema: Schema,
	uiSchema: UiSchemaRoot
): { schema: Schema; uiSchema: UiSchemaRoot } {
	const next = rewrite(schema, uiSchema, false, true);
	return { schema: next.schema as Schema, uiSchema: next.ui as UiSchemaRoot };
}
