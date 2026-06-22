// ForgeBranding API client for the forge-branding sidecar.
// The sidecar URL is read from the VITE_FORGE_BRANDING_URL environment variable.

export interface ForgeBrandingProfile {
	org_id: string;
	app_name: string;
	logo_url: string;
	service_banner: string;
	theme_tokens?: Record<string, string>;
}

const getForgeBrandingURL = (): string => {
	return (import.meta.env.VITE_FORGE_BRANDING_URL as string | undefined) ?? "";
};

export const forgeBrandingAPI = {
	getProfile: async (orgID: string): Promise<ForgeBrandingProfile> => {
		const base = getForgeBrandingURL();
		if (!base) throw new Error("VITE_FORGE_BRANDING_URL not set");
		const resp = await fetch(`${base}/api/v1/branding/${orgID}`);
		if (!resp.ok) throw new Error(`getProfile: ${resp.status}`);
		return resp.json() as Promise<ForgeBrandingProfile>;
	},

	upsertProfile: async (
		orgID: string,
		profile: Partial<ForgeBrandingProfile>,
	): Promise<ForgeBrandingProfile> => {
		const base = getForgeBrandingURL();
		if (!base) throw new Error("VITE_FORGE_BRANDING_URL not set");
		const resp = await fetch(`${base}/api/v1/branding/${orgID}`, {
			method: "PUT",
			headers: { "Content-Type": "application/json" },
			body: JSON.stringify({ ...profile, org_id: orgID }),
		});
		if (!resp.ok) throw new Error(`upsertProfile: ${resp.status}`);
		return resp.json() as Promise<ForgeBrandingProfile>;
	},

	applyProfile: async (orgID: string): Promise<void> => {
		const base = getForgeBrandingURL();
		if (!base) throw new Error("VITE_FORGE_BRANDING_URL not set");
		const resp = await fetch(`${base}/api/v1/branding/${orgID}/apply`, {
			method: "POST",
		});
		if (!resp.ok) throw new Error(`applyProfile: ${resp.status}`);
	},
};
