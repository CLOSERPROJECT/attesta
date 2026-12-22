import { getRootUiSchemaTitleByPath, type Schema, type UiSchemaRoot } from '@sjsf/form';

/**
 * createForm skips onSubmit when Ajv fails; exact-path getFieldErrors
 * misses nested map/<id> errors. Helpers surface both.
 */

export type SubmitValidationError = {
	path: ReadonlyArray<string | number>;
	message: string;
};

type FormSchemas = { schema: Schema; uiSchema: UiSchemaRoot };

/** Messages whose path equals `parent` or is nested under it. */
export function messagesUnderPath(
	errors: ReadonlyArray<SubmitValidationError>,
	parent: ReadonlyArray<string | number>
): string[] {
	const out: string[] = [];
	for (const err of errors) {
		if (err.path.length < parent.length) continue;
		let under = true;
		for (let i = 0; i < parent.length; i++) {
			if (err.path[i] !== parent[i]) {
				under = false;
				break;
			}
		}
		if (!under) continue;
		if (err.message) out.push(err.message);
	}
	return out;
}

/** Exact-path only — contrast with messagesUnderPath for nested cells. */
export function messagesAtExactPath(
	errors: ReadonlyArray<SubmitValidationError>,
	path: ReadonlyArray<string | number>
): string[] {
	const out: string[] = [];
	for (const err of errors) {
		if (err.path.length !== path.length) continue;
		if (path.every((p, i) => err.path[i] === p) && err.message) out.push(err.message);
	}
	return out;
}

type SchemaNode = { [key: string]: unknown };

const nodesIn = (value: unknown): SchemaNode[] =>
	(Array.isArray(value) ? value : [value]).filter(
		(node) => node !== null && typeof node === 'object'
	);

/** A property can be declared by a branch of the schema instead of the schema itself. */
function propertyOf(node: SchemaNode | undefined, name: string): SchemaNode | undefined {
	if (!node) return undefined;
	const own = nodesIn(node.properties)[0]?.[name] ?? node.additionalProperties;
	if (own && typeof own === 'object') return own as SchemaNode;
	const { then, else: otherwise, allOf, anyOf, oneOf, dependencies } = node;
	const branches = [then, otherwise, allOf, anyOf, oneOf, Object.values(dependencies ?? {})];
	for (const branch of branches.flatMap(nodesIn)) {
		const found = propertyOf(branch, name);
		if (found) return found;
	}
	return undefined;
}

/** The field as the form names it: `Panels 2, Panel ID`. */
function fieldName(path: SubmitValidationError['path'], { schema, uiSchema }: FormSchemas): string {
	const parts: string[] = [];
	let node: SchemaNode | undefined = schema as SchemaNode;
	path.forEach((key, depth) => {
		if (typeof key === 'number') {
			node = nodesIn(node?.items)[0];
			parts.push(`${parts.pop() ?? ''} ${key + 1}`.trim());
			return;
		}
		node = propertyOf(node, key);
		const title =
			getRootUiSchemaTitleByPath(uiSchema, path.slice(0, depth + 1) as never) ?? node?.title;
		parts.push(typeof title === 'string' && title !== '' ? title : key);
	});
	return parts.join(', ');
}

/** One line for each thing to put right, for a reader who does not see the fields. */
export function submitErrorLines(
	errors: ReadonlyArray<SubmitValidationError>,
	schemas: FormSchemas
): string[] {
	const lines = errors.map(({ path, message }) =>
		path.length > 0 ? `${fieldName(path, schemas)}: ${message}` : message
	);
	return [...new Set(lines)];
}
