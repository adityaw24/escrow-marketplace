"use client";

import { useState, type FormEvent } from "react";

import { Field, FormError, FormField, selectClass, textareaClass } from "@/components/form";
import { Button, Card } from "@/components/ui";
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
    <Card className="p-5 sm:p-6">
      <form onSubmit={handleSubmit}>
        <FormError message={error} />
        <Field
          label="Title"
          name="title"
          defaultValue={initial?.title}
          minLength={5}
          maxLength={120}
          required
          placeholder="e.g. Professional logo design"
          error={fields.title}
        />
        <FormField
          label="Description"
          hint="What the buyer gets, what you need from them, and how many revisions."
          error={fields.description}
        >
          <textarea
            name="description"
            defaultValue={initial?.description}
            minLength={20}
            maxLength={5000}
            rows={5}
            required
            className={textareaClass}
          />
        </FormField>
        <div className="grid gap-x-4 sm:grid-cols-3">
          <FormField label="Category" error={fields.category}>
            <select name="category" defaultValue={initial?.category ?? "design"} className={selectClass}>
              {CATEGORIES.map((c) => (
                <option key={c.value} value={c.value}>
                  {c.label}
                </option>
              ))}
            </select>
          </FormField>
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
        <div className="flex gap-2 pt-1">
          <Button type="submit" loading={pending}>
            {pending ? "Saving…" : submitLabel}
          </Button>
          {onCancel && (
            <Button type="button" variant="ghost" onClick={onCancel}>
              Cancel
            </Button>
          )}
        </div>
      </form>
    </Card>
  );
}
