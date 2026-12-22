import { updateErrors, validate, type FormState } from '@sjsf/form';
import { untrack } from 'svelte';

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
 * as soon as its field is right. A field the refusal did not name stays quiet: the person may
 * not have reached it.
 */
export class SubmitErrors {
	#current = $state.raw<readonly SubmitValidationError[]>([]);
	readonly #onChange: (errors: readonly SubmitValidationError[]) => void;

	constructor(onChange: (errors: readonly SubmitValidationError[]) => void) {
		this.#onChange = onChange;
	}

	set(errors: readonly SubmitValidationError[]): void {
		this.#current = errors;
		this.#onChange(errors);
	}

	/** Follows the value until the caller stops it; then nothing is wrong any more. */
	follow<T>(form: FormState<T>, getValue: () => T): () => void {
		const stop = $effect.root(() => {
			$effect(() => {
				const refused = this.#current;
				if (refused.length === 0) return;
				// Subscribes to rows added deep inside, as in syncDeepLocalToDraft.
				JSON.stringify(getValue());
				const left = stillWrong(refused, validate(form).errors ?? []);
				if (JSON.stringify(left) === JSON.stringify(refused)) return;
				untrack(() => {
					updateErrors(form, left);
					this.set(left);
				});
			});
		});
		return () => {
			stop();
			this.set([]);
		};
	}
}
