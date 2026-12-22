export type ActingRole = { slug: string; name: string };

/**
 * Which role the person acts in, on one open form. The server offers roles only
 * when several of theirs may complete the Task; the pick is never stored.
 */
export class ActingRoleChoice {
	#offered: () => readonly ActingRole[] | undefined;
	#picked = $state('');
	#refused = $state(0);

	constructor(offered: () => readonly ActingRole[] | undefined) {
		this.#offered = offered;
	}

	/** Empty when there is nothing to ask. */
	get choices(): readonly ActingRole[] {
		const offered = this.#offered() ?? [];
		return offered.length > 1 ? offered : [];
	}

	get role(): string | undefined {
		return this.choices.some((c) => c.slug === this.#picked) ? this.#picked : undefined;
	}

	/** A submit was stopped and the choice is still open. */
	get missing(): boolean {
		return this.#refused > 0 && this.unanswered;
	}

	/** Changes on each stopped submit, so the message is announced again. */
	get refusals(): number {
		return this.#refused;
	}

	pick = (slug: string): void => {
		this.#picked = slug;
	};

	/** A choice is offered and none is made. */
	get unanswered(): boolean {
		return this.choices.length > 0 && this.role === undefined;
	}

	/** For a submit press: counts it when the choice is still open, so the message shows. */
	flagUnanswered(): void {
		if (this.unanswered) this.#refused += 1;
	}
}
