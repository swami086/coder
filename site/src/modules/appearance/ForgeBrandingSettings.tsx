import { useFormik } from "formik";
import type { FC } from "react";
import { toast } from "sonner";
import {
	useApplyForgeBrandingProfile,
	useForgeBrandingProfile,
	useUpsertForgeBrandingProfile,
} from "#/api/queries/forgeBranding";
import { Button } from "#/components/Button/Button";
import { Input } from "#/components/Input/Input";

interface ForgeBrandingSettingsProps {
	orgID: string;
}

export const ForgeBrandingSettings: FC<ForgeBrandingSettingsProps> = ({
	orgID,
}) => {
	const { data: profile } = useForgeBrandingProfile(orgID);
	const upsert = useUpsertForgeBrandingProfile(orgID);
	const apply = useApplyForgeBrandingProfile(orgID);

	// All hooks must be called before any conditional return.
	const form = useFormik({
		enableReinitialize: true,
		initialValues: {
			app_name: profile?.app_name ?? "",
			logo_url: profile?.logo_url ?? "",
			service_banner: profile?.service_banner ?? "",
		},
		onSubmit: async (values) => {
			const mutation = upsert
				.mutateAsync(values)
				.then(() => apply.mutateAsync());

			await toast.promise(mutation, {
				loading: "Saving branding profile...",
				success: "Branding profile saved and applied.",
				error: "Failed to save branding profile.",
			});
		},
	});

	// Render nothing when the sidecar URL is not configured.
	if (!(import.meta.env.VITE_FORGE_BRANDING_URL as string | undefined)) {
		return null;
	}

	return (
		<section className="mt-8">
			<h2 className="text-lg font-semibold text-content-primary mb-1">
				Forge Branding (per-org)
			</h2>
			<p className="text-sm text-content-secondary mb-4">
				Override the application name, logo, and banner for this organization.
				Changes are applied immediately to the Coder deployment.
			</p>
			<form onSubmit={form.handleSubmit} className="space-y-4">
				<div>
					<label className="block text-sm font-medium text-content-primary mb-1">
						Application Name
					</label>
					<Input
						name="app_name"
						value={form.values.app_name}
						onChange={form.handleChange}
						placeholder="Forge"
					/>
				</div>
				<div>
					<label className="block text-sm font-medium text-content-primary mb-1">
						Logo URL
					</label>
					<Input
						name="logo_url"
						value={form.values.logo_url}
						onChange={form.handleChange}
						placeholder="https://example.com/logo.png"
					/>
				</div>
				<div>
					<label className="block text-sm font-medium text-content-primary mb-1">
						Service Banner
					</label>
					<Input
						name="service_banner"
						value={form.values.service_banner}
						onChange={form.handleChange}
						placeholder="Welcome to Forge"
					/>
				</div>
				<Button
					type="submit"
					disabled={
						form.isSubmitting || upsert.isPending || apply.isPending
					}
				>
					{form.isSubmitting ? "Saving..." : "Save Branding"}
				</Button>
			</form>
		</section>
	);
};
