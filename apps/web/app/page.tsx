"use client";

import { useAuth } from "@clerk/nextjs";
import { useEffect, useState } from "react";
import { AccountsSection } from "./accounts-section";
import { AddContentForm } from "./add-content-form";
import { authorizedFetch, type Content, type PlatformAccount } from "./api";

type AccountState = "loading" | "ready" | "error";
type ContentState = "loading" | "ready" | "error";

export default function Home() {
	return (
		<main>
			<h1>Mesh</h1>
			{process.env.NEXT_PUBLIC_CLERK_PUBLISHABLE_KEY ? <ContentPage /> : <SignedOut />}
		</main>
	);
}

function SignedOut() {
	return <p>Upload your video once, publish it to your accounts, and keep the results in one place.</p>;
}

function ContentPage() {
	const { getToken, isLoaded, isSignedIn } = useAuth();
	const [account, setAccount] = useState<AccountState>("loading");
	const [content, setContent] = useState<Content[]>([]);
	const [contentState, setContentState] = useState<ContentState>("loading");
	const [selectedAccount, setSelectedAccount] = useState<PlatformAccount | null>(null);
	// Why a video didn't upload, by content ID. Kept only until the page reloads.
	const [uploadErrors, setUploadErrors] = useState(() => new Map<number, string>());

	useEffect(() => {
		let cancelled = false;

		if (!isLoaded || !isSignedIn) return;

		setAccount("loading");
		authorizedFetch(getToken, "/api/me")
			.then((response) => {
				if (!response.ok) throw new Error("Could not load current user");
			})
			.then(() => {
				if (!cancelled) {
					setAccount("ready");
				}
			})
			.catch(() => {
				if (!cancelled) {
					setAccount("error");
				}
			});

		return () => {
			cancelled = true;
		};
	}, [getToken, isLoaded, isSignedIn]);

	useEffect(() => {
		let cancelled = false;

		if (account !== "ready") return;

		setContentState("loading");
		authorizedFetch(getToken, "/api/content")
			.then(async (response) => {
				if (!response.ok) throw new Error("Could not load content");
				return (await response.json()) as Content[];
			})
			.then((items) => {
				if (!cancelled) {
					setContent(items);
					setContentState("ready");
				}
			})
			.catch(() => {
				if (!cancelled) {
					setContentState("error");
				}
			});

		return () => {
			cancelled = true;
		};
	}, [account, getToken]);

	function addItem(item: Content, uploadError?: string) {
		setContent((items) => [...items.filter((existing) => existing.content_id !== item.content_id), item]);
		setContentState("ready");
		if (uploadError !== undefined) {
			setUploadErrors((errors) => new Map(errors).set(item.content_id, uploadError));
		}
	}

	function videoStatus(item: Content) {
		if (item.original_filename) return item.original_filename;
		const uploadError = uploadErrors.get(item.content_id);
		if (uploadError !== undefined) return <span role="alert">Video didn't upload: {uploadError}</span>;
		return "No video";
	}

	if (!isLoaded || !isSignedIn) return <SignedOut />;
	if (account === "loading") return <p role="status">Setting up your Mesh account...</p>;
	if (account === "error") return <p role="alert">Could not set up your Mesh account. Reload the page to try again.</p>;

	return (
		<>
			<AccountsSection onSelect={setSelectedAccount} />
			<AddContentForm onAdd={addItem} />
			{contentState === "loading" && <p role="status">Loading your content...</p>}
			{contentState === "error" && <p role="alert">Could not load your content. Reload the page to try again.</p>}
			{contentState === "ready" && content.length === 0 && <p>You haven't added anything yet.</p>}
			{contentState === "ready" && content.length > 0 && (
				<ul>
					{content.map((item) => (
						<li key={item.content_id}>
							{item.title} <small><time dateTime={item.created_at}>{new Date(item.created_at).toLocaleDateString()}</time></small>{" "}
							{videoStatus(item)}
						</li>
					))}
				</ul>
			)}
		</>
	);
}
