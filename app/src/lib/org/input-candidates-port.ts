/** Wire shapes of GET /api/org/input-candidates and POST /api/org/input-resolve. */
export type PassportCandidate = {
	digitalLink: string;
	org: string;
	stream: string;
	kind: string;
	subjectId: string;
	lot: string;
	serial: string;
	productName?: string;
	issuedAt: string;
	/** Passports that already name this one as an input; only sent for the viewer's own Org. */
	usedIn?: number;
};

export type CandidatePage = { items: PassportCandidate[]; next?: string };

/** One declared Passport input of the open Task's stream. */
export type InputRef = { stream: string; kind: string; field: string };

export type InputResolveError = { code: string; message: string };

export type InputResolveResult = {
	candidate?: PassportCandidate | null;
	error?: InputResolveError | null;
};

export type InputCandidatesPort = {
	list(input: InputRef, query: { q?: string; cursor?: string }): Promise<CandidatePage>;
	/** `raw` is a scanned URL or a pasted Digital Link path. */
	resolve(input: InputRef, raw: string): Promise<InputResolveResult>;
};

export class InputCandidatesHttpError extends Error {
	readonly status: number;

	constructor(message: string, status: number) {
		super(message);
		this.name = 'InputCandidatesHttpError';
		this.status = status;
	}
}
