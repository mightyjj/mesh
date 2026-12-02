import { useAuth } from "@clerk/nextjs";
import { useEffect, useState } from "react";
import { apiErrorMessage, authorizedFetch, type PlatformAccount } from "./api";

type AccountState = "loading" | "ready" | "error";

export function AccountsSection({ onSelect }: { onSelect: (account: PlatformAccount | null) => void }) {
	const { getToken } = useAuth();
	const [accounts, setAccounts] = useState<PlatformAccount[]>([]);
	const [selectedAccountID, setSelectedAccountID] = useState<number | null>(null);
	const [state, setState] = useState<AccountState>("loading");
	const [creating, setCreating] = useState(false);
	const [error, setError] = useState("");

	useEffect(() => {
		let cancelled = false;
		authorizedFetch(getToken, "/api/platform-accounts")
			.then(async (response) => {
				if (!response.ok) throw new Error((await apiErrorMessage(response)) ?? "Could not load accounts");
				return (await response.json()) as PlatformAccount[];
			})
			.then((items) => {
				if (cancelled) return;
				setAccounts((current) => [...items, ...current.filter((account) => !items.some((item) => item.platform_account_id === account.platform_account_id))]);
				setState("ready");
			})
			.catch((reason: unknown) => {
				if (!cancelled) {
					setState("error");
					setError(reason instanceof Error ? reason.message : "Could not load accounts");
				}
			});
		return () => {
			cancelled = true;
		};
	}, [getToken, onSelect]);

	useEffect(() => {
		const account = accounts.find((item) => item.platform_account_id === selectedAccountID) ?? accounts[0] ?? null;
		onSelect(account);
	}, [accounts, onSelect, selectedAccountID]);

	async function createAccount() {
		setCreating(true);
		setError("");
		try {
			const response = await authorizedFetch(getToken, "/api/platform-accounts", { method: "POST" });
			if (!response.ok) throw new Error((await apiErrorMessage(response)) ?? "Could not create account");
			const account = (await response.json()) as PlatformAccount;
			setAccounts((items) => [...items.filter((item) => item.platform_account_id !== account.platform_account_id), account]);
			setState("ready");
			setSelectedAccountID(account.platform_account_id);
		} catch (reason: unknown) {
			setError(reason instanceof Error ? reason.message : "Could not create account");
		} finally {
			setCreating(false);
		}
	}

	return (
		<section aria-labelledby="accounts-heading">
			<h2 id="accounts-heading">Accounts</h2>
			<p>Choose where Mesh will publish.</p>
			<button type="button" onClick={createAccount} disabled={creating}>
				{creating ? "Creating account..." : "Create fake account"}
			</button>
			{state === "loading" && <p role="status">Loading your accounts...</p>}
			{state === "error" && <p role="alert">{error}</p>}
			{error && state !== "error" && <p role="alert">{error}</p>}
			{state === "ready" && accounts.length === 0 && <p>No accounts yet.</p>}
			{accounts.length > 0 && (
				<label htmlFor="platform-account">
					Account
					<select
						id="platform-account"
						value={selectedAccountID ?? accounts[0].platform_account_id}
						onChange={(event) => setSelectedAccountID(Number(event.target.value))}
					>
						{accounts.map((account) => (
							<option key={account.platform_account_id} value={account.platform_account_id}>
								{account.display_name}
							</option>
						))}
					</select>
				</label>
			)}
		</section>
	);
}
