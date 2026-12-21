/** GET /api/org/passports — Passports issued for one Org stream instance. */

/** A neighbour in the Passport chain: a frozen input, or a Passport that consumes this one. */
export type LinkedPassport = {
	field?: string;
	org: string;
	stream: string;
	kind?: string;
	subjectId: string;
	label: string;
	issuedAt?: string;
	digitalLink: string;
};

export type InstancePassport = {
	subjectId: string;
	label: string;
	issuedAt?: string;
	digitalLink: string;
	inputs: LinkedPassport[];
	usedIn: LinkedPassport[];
};

export type InstancePassportsView = {
	passports: InstancePassport[];
};
