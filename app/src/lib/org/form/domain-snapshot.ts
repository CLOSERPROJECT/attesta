/** Org domain slice for chrome / Derived bindings (entity kinds only; Submissions are never bound, ADR-0020). */

export type EntityFacts = Record<string, unknown>;

export type EntityMap = Record<string, EntityFacts>;

/** Server bag: kind names are Org Config vocabulary (e.g. lot / pallet / container). */
export type DomainSnapshot = {
	jobInstances?: unknown[];
} & Record<string, EntityMap | unknown[] | undefined>;

export function listEntities(snapshot: DomainSnapshot, entity: string): EntityMap {
	const value = snapshot[entity];
	if (value == null || Array.isArray(value) || typeof value !== 'object') {
		return {};
	}
	return value as EntityMap;
}

export function emptySnapshot(): DomainSnapshot {
	return { jobInstances: [] };
}
