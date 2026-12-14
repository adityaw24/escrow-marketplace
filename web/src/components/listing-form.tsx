"use client";

import { useState, type FormEvent } from "react";

import { Field, FieldError, FormError, inputClass } from "@/components/form";
import { ApiError, type Category, type Listing, type ListingInput } from "@/lib/api";
import { CATEGORIES } from "@/lib/format";

type Props = {
  initial?: Listing;
  submitLabel: string;
  onSubmit: (input: ListingInput) => Promise<void>;
  onCancel?: () => void;
};

export function ListingForm({ initial, submitLabel, onSubmit, onCancel }: Props) {
  const [error, setError] = useState<string | null>(null);
  const [fields, setFields] = useState<Record<string, string>>({});
  const [pending, setPending] = useState(false);

  async function handleSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const formEl = e.currentTarget;
    const form = new FormData(formEl);
    setPending(true);
    setError(null);
    setFields({});
    try {
      await onSubmit({
        title: String(form.get("title")),
        description: String(form.get("description")),
        category: String(form.get("category")) as Category,
        price: Number(form.get("price")),
        delivery_days: Number(form.get("delivery_days")),
      });
      if (!initial) formEl.reset();
    } catch (err) {
      if (err instanceof ApiError) {
        setError(err.message);
        setFields(err.fields);
      } else {
        setError("Could not reach the server");
      }
    } finally {
      setPending(false);
    }
  }

  return (
    <form onSubmit={handleSubmit} className="rounded-xl border border-black/10 p-6 dark:border-white/15">
      <FormError message={error} />
      <Field label="Title" name="title" defaultValue={initial?.title} minLength={5} maxLength={120} required error={fields.title} />
      <label className="mb-4 block text-sm">
        <span className="mb-1 block font-medium">Description</span>
        <textarea
          name="description"
          defaultValue={initial?.description}
          minLength={20}
          maxLength={5000}
          rows={5}
          required
          className={inputClass}
        />
        <FieldError message={fields.description} />
      </label>
      <div className="grid gap-x-4 sm:grid-cols-3">
        <label className="mb-4 block text-sm">
          <span className="mb-1 block font-medium">Category</span>
          <select name="category" defaultValue={initial?.category ?? "design"} className={inputClass}>
            {CATEGORIES.map((c) => (
              <option key={c.value} value={c.value}>
                {c.label}
              </option>
            ))}
          </select>
          <FieldError message={fields.category} />
        </label>
        <Field
          label="Price (Rp)"
          name="price"
          type="number"
          min={10000}
          max={100000000}
          step={1000}
          defaultValue={initial?.price}
          required
          error={fields.price}
        />
        <Field
          label="Delivery (days)"
          name="delivery_days"
          type="number"
          min={1}
          max={90}
          defaultValue={initial?.delivery_days ?? 3}
          required
          error={fields.delivery_days}
        />
      </div>
      <div className="flex gap-3">
        <button
          type="submit"
          disabled={pending}
          className="rounded-md bg-emerald-600 px-4 py-2 font-medium text-white hover:bg-emerald-700 disabled:opacity-60"
        >
          {pending ? "Saving…" : submitLabel}
        </button>
        {onCancel && (
          <button type="button" onClick={onCancel} className="rounded-md border border-black/15 px-4 py-2 dark:border-white/20">
            Cancel
          </button>
        )}
      </div>
    </form>
  );
}
