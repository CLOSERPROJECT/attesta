import { updateErrors, validate, type FormState } from '@sjsf/form';
import { untrack } from 'svelte';

import { holdErrors, stillHeld, type HeldError } from './server-errors.js';
import type { SubmitValidationError } from './submit-validation.js';

/** What `now` says about the fields that `refused` named. */
export function stillWrong(
	refused: readonly SubmitValidationError[],
	now: readonly SubmitValidationError[]
): readonly SubmitValidationError[] {
	const named = refused.map(({ path }) => JSON.stringify(path));
	return now.filter(({ path }) => named.includes(JSON.stringify(path)));
}

/**
 * The form library keeps the errors of a refused submit until the next one. Here each goes away
 * as soon as its field is right, or for one of the server as soon as its value changes. A field
 * the refusal did not name stays quiet: the person may not have reached it.
 */
export class SubmitErrors {
	#current = $state.raw<readonly SubmitValidationError[]>([]);
	#server = $state.raw<readonly HeldError[]>([]);
	readonly #onChange: (errors: readonly SubmitValidationError[]) => void;

	constructor(onChange: (errors: readonly SubmitValidationError[]) => void) {
		this.#onChange = onChange;
	}

	set(errors: readonly SubmitValidationError[]): void {
		this.#current = errors;
		this.#server = [];
		this.#onChange(errors);
	}

	/** The server refused `value`, which the form accepted. */
	refuse<T>(form: FormState<T>, errors: readonly SubmitValidationError[], value: T): void {
		this.#current = [];
		this.#server = holdErrors(errors, value);
		updateErrors(form, [...errors]);
		this.#onChange(errors);
	}

	/** Follows the value until the caller stops it; then nothing is wrong any more. */
	follow<T>(form: FormState<T>, getValue: () => T): () => void {
		const stop = $effect.root(() => {
			$effect(() => {
				const refused = this.#current;
				const held = this.#server;
				if (refused.length === 0 && held.length === 0) return;
				const value = getValue();
				// Subscribes to rows added deep inside, as in syncDeepLocalToDraft.
				JSON.stringify(value);
				const left =
					refused.length === 0 ? refused : stillWrong(refused, validate(form).errors ?? []);
				const heldLeft = stillHeld(held, value);
				if (heldLeft.length === held.length && JSON.stringify(left) === JSON.stringify(refused)) {
					return;
				}
				untrack(() => {
					const errors = [...left, ...heldLeft.map(({ path, message }) => ({ path, message }))];
					updateErrors(form, errors);
					this.#current = left;
					this.#server = heldLeft;
					this.#onChange(errors);
				});
			});
		});
		return () => {
			stop();
			this.set([]);
		};
	}
}
