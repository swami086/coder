import {
	useMutation,
	useQuery,
	useQueryClient,
} from "react-query";
import {
	forgeBrandingAPI,
	type ForgeBrandingProfile,
} from "#/api/forgeBranding";

export const forgeBrandingKeys = {
	profile: (orgID: string) => ["forge", "branding", orgID] as const,
};

export const useForgeBrandingProfile = (orgID: string | undefined) => {
	return useQuery({
		queryKey: forgeBrandingKeys.profile(orgID ?? ""),
		queryFn: () => forgeBrandingAPI.getProfile(orgID!),
		enabled:
			Boolean(orgID) &&
			Boolean(import.meta.env.VITE_FORGE_BRANDING_URL as string | undefined),
		retry: false,
	});
};

export const useUpsertForgeBrandingProfile = (orgID: string) => {
	const queryClient = useQueryClient();
	return useMutation({
		mutationFn: (profile: Partial<ForgeBrandingProfile>) =>
			forgeBrandingAPI.upsertProfile(orgID, profile),
		onSuccess: async () => {
			await queryClient.invalidateQueries({
				queryKey: forgeBrandingKeys.profile(orgID),
			});
		},
	});
};

export const useApplyForgeBrandingProfile = (orgID: string) => {
	return useMutation({
		mutationFn: () => forgeBrandingAPI.applyProfile(orgID),
	});
};
