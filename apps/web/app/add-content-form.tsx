import { useAuth } from "@clerk/nextjs";
import { FormEvent, useState } from "react";
import { authorizedFetch, type Content } from "./api";

export function AddContentForm({ onAdd }: { onAdd: (item: Content) => void }) {
	const { getToken } = useAuth();
	const [title, setTitle] = useState("");
	const [titleError, setTitleError] = useState(false);
	const [submitError, setSubmitError] = useState(false);
	const [submitting, setSubmitting] = useState(false);

	async function addContent(event: FormEvent<HTMLFormElement>) {
		event.preventDefault();
		if (!title.trim()) {
			setTitleError(true);
			return;
		}

		setSubmitError(false);
		setSubmitting(true);
		try {
			const response = await authorizedFetch(getToken, "/api/content", {
				method: "POST",
				headers: { "Content-Type": "application/json" },
				body: JSON.stringify({ title }),
			});
			if (!response.ok) throw new Error("Could not create content");
			const item = (await response.json()) as Content;
			onAdd(item);
			setTitle("");
		} catch {
			setSubmitError(true);
		} finally {
			setSubmitting(false);
		}
	}

	return (
		<form onSubmit={addContent} aria-busy={submitting}>
			<label htmlFor="content-title">Title</label>
			<input
				id="content-title"
				value={title}
				onChange={(event) => {
					setTitle(event.target.value);
					setTitleError(false);
				}}
				aria-describedby={titleError ? "title-helper title-error" : "title-helper"}
				aria-invalid={titleError || undefined}
			/>
			<p id="title-helper">Just for you. This isn't the caption you publish.</p>
			{titleError && <p id="title-error" role="alert">Enter a title</p>}
			<button type="submit" disabled={submitting}>{submitting ? "Adding..." : "Add content"}</button>
			{submitError && <p role="alert">Could not add that. Try again.</p>}
		</form>
	);
}
