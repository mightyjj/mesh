import { useEffect, useState } from "react";
import { apiErrorMessage, authorizedFetch, type Content, type PlatformAccount, type Post } from "./api";

const maxCaptionCharacters = 2200;

export function ContentItem({
	item,
	getToken,
	selectedAccount,
	uploadError,
}: {
	item: Content;
	getToken: () => Promise<string | null>;
	selectedAccount: PlatformAccount | null;
	uploadError?: string;
}) {
	const [posts, setPosts] = useState<Post[]>([]);
	const [postsState, setPostsState] = useState<"loading" | "ready" | "error">(item.original_filename ? "loading" : "ready");
	const [caption, setCaption] = useState("");
	const [publishing, setPublishing] = useState(false);
	const [publishError, setPublishError] = useState("");
	const [publishNotice, setPublishNotice] = useState("");

	useEffect(() => {
		if (!item.original_filename) return;
		let cancelled = false;
		authorizedFetch(getToken, `/api/content/${item.content_id}/posts`)
			.then(async (response) => {
				if (!response.ok) throw new Error((await apiErrorMessage(response)) ?? "Could not load publication results");
				return (await response.json()) as Post[];
			})
			.then((items) => {
				if (!cancelled) {
					setPosts((current) => [...items, ...current.filter((post) => !items.some((item) => item.post_id === post.post_id))].sort((a, b) => a.post_id - b.post_id));
					setPostsState("ready");
				}
			})
			.catch(() => {
				if (!cancelled) setPostsState("error");
			});
		return () => {
			cancelled = true;
		};
	}, [getToken, item.content_id, item.original_filename]);

	async function publish() {
		if (!selectedAccount || [...caption].length > maxCaptionCharacters) return;
		setPublishing(true);
		setPublishError("");
		setPublishNotice("");
		try {
			const response = await authorizedFetch(getToken, `/api/content/${item.content_id}/publish`, {
				method: "POST",
				headers: { "Content-Type": "application/json" },
				body: JSON.stringify({ platform_account_id: selectedAccount.platform_account_id, caption }),
			});
			if (!response.ok) throw new Error((await apiErrorMessage(response)) ?? "Could not publish content");
			const post = (await response.json()) as Post;
			setPosts((items) => [...items.filter((existing) => existing.post_id !== post.post_id), post].sort((a, b) => a.post_id - b.post_id));
			setPostsState("ready");
			setPublishNotice(post.status === "published" ? "Published." : "Publishing failed; see the reason below.");
		} catch (reason: unknown) {
			setPublishError(reason instanceof Error ? reason.message : "Could not publish content");
		} finally {
			setPublishing(false);
		}
	}

	return (
		<li>
			{item.title} <small><time dateTime={item.created_at}>{new Date(item.created_at).toLocaleDateString()}</time></small>{" "}
			{item.original_filename ? item.original_filename : uploadError ? <span role="alert">Video didn't upload: {uploadError}</span> : "No video"}
			{item.original_filename && (
				<>
					<label htmlFor={`caption-${item.content_id}`}>Caption</label>
					<textarea
						id={`caption-${item.content_id}`}
						value={caption}
						onChange={(event) => setCaption(event.target.value)}
						aria-describedby={`caption-help-${item.content_id}`}
					/>
					<p id={`caption-help-${item.content_id}`}>{[...caption].length}/{maxCaptionCharacters} characters</p>
					<button type="button" onClick={publish} disabled={!selectedAccount || publishing || [...caption].length > maxCaptionCharacters}>
						{publishing ? "Publishing..." : "Publish"}
					</button>
						<p role="status">{publishNotice}</p>
					{publishError && <p role="alert">{publishError}</p>}
					{postsState === "loading" && <p role="status">Loading publication results...</p>}
					{postsState === "error" && <p role="alert">Could not load publication results. Reload the page to try again.</p>}
					{posts.length > 0 && (
						<ul>
							{posts.map((post) => (
								<li key={post.post_id}>
									<span>Account: {post.platform_account_id}</span>{" "}
									<span>Status: {post.status}</span>{" "}
									{post.status === "published" ? <span>External ID: {post.external_post_id}</span> : <span>Failure: {post.failure_reason}</span>}
								</li>
							))}
						</ul>
					)}
				</>
			)}
		</li>
	);
}
