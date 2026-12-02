import { useAuth } from "@clerk/nextjs";
import { FormEvent, useRef, useState } from "react";
import { apiErrorMessage, authorizedFetch, type Content } from "./api";

// Shown when an upload fails without a message from the API, for example when the connection drops.
const uploadFailedFallback = "could not reach the server";

export function AddContentForm({ onAdd }: { onAdd: (item: Content, uploadError?: string) => void }) {
	const { getToken } = useAuth();
	const [title, setTitle] = useState("");
	const [titleError, setTitleError] = useState(false);
	const [submitError, setSubmitError] = useState(false);
	const [submitting, setSubmitting] = useState(false);
	const [status, setStatus] = useState("");
	const videoInput = useRef<HTMLInputElement>(null);

	async function addContent(event: FormEvent<HTMLFormElement>) {
		event.preventDefault();
		if (!title.trim()) {
			setTitleError(true);
			return;
		}
		// The input is required, so the browser only submits once a video is chosen.
		const video = videoInput.current?.files?.[0];
		if (!video) return;

		setSubmitError(false);
		setStatus("");
		setSubmitting(true);
		let item: Content;
		try {
			const response = await authorizedFetch(getToken, "/api/content", {
				method: "POST",
				headers: { "Content-Type": "application/json" },
				body: JSON.stringify({ title }),
			});
			if (!response.ok) throw new Error("Could not create content");
			item = (await response.json()) as Content;
		} catch {
			setSubmitError(true);
			setSubmitting(false);
			return;
		}

		// The item is saved now and will be listed even if its video doesn't upload,
		// so the form is cleared for the next one.
		setTitle("");
		if (videoInput.current) videoInput.current.value = "";

		// No Content-Type header: the browser sets it, with the multipart boundary.
		const body = new FormData();
		body.append("file", video);
		let uploadError: string | undefined;
		try {
			const response = await authorizedFetch(getToken, `/api/content/${item.content_id}/media`, { method: "POST", body });
			if (response.ok) {
				const media = (await response.json()) as Pick<Content, "original_filename" | "mime_type" | "byte_size">;
				item = { ...item, original_filename: media.original_filename, mime_type: media.mime_type, byte_size: media.byte_size };
			} else {
				uploadError = (await apiErrorMessage(response)) ?? uploadFailedFallback;
			}
		} catch {
			uploadError = uploadFailedFallback;
		}
		onAdd(item, uploadError);
		setStatus(uploadError === undefined ? "Video uploaded." : "");
		setSubmitting(false);
	}

	return (
		<form onSubmit={addContent}>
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
			<label htmlFor="content-video">Video</label>
			<input id="content-video" ref={videoInput} type="file" accept="video/mp4,video/webm" required />
			<button type="submit" disabled={submitting}>Add content</button>
			{/* Always rendered, so screen readers announce the text when it appears. */}
			<p role="status">{submitting ? "Uploading..." : status}</p>
			{submitError && <p role="alert">Could not add that. Try again.</p>}
		</form>
	);
}
