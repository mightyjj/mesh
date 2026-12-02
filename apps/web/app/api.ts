export type Content = {
	content_id: number;
	title: string;
	original_filename: string | null;
	mime_type: string | null;
	byte_size: number | null;
	created_at: string;
};

export type PlatformAccount = {
	platform_account_id: number;
	platform: "fake";
	external_account_id: string;
	display_name: string;
	created_at: string;
	updated_at: string;
};

export type Post = {
	post_id: number;
	content_id: number;
	platform_account_id: number;
	caption: string;
	status: "published" | "failed";
	external_post_id: string | null;
	failure_reason: string | null;
	created_at: string;
	updated_at: string;
};

// Calls the Mesh API through the web app's rewrites as the signed-in Clerk user.
export async function authorizedFetch(getToken: () => Promise<string | null>, path: string, init: RequestInit = {}) {
	const token = await getToken();
	if (!token) throw new Error("Could not load session token");
	const headers = new Headers(init.headers);
	headers.set("Authorization", `Bearer ${token}`);
	return fetch(path, { ...init, headers });
}

// The API explains each failure as {"error": "..."}. A reply without one, such as a
// proxy's error page, gives undefined.
export async function apiErrorMessage(response: Response): Promise<string | undefined> {
	try {
		const { error } = await response.json();
		if (typeof error === "string" && error !== "") return error;
	} catch {
		// The body isn't JSON.
	}
	return undefined;
}
