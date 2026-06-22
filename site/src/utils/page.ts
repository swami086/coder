export const pageTitle = (
	...crumbs: Array<string | boolean | undefined | null>
): string => {
	return [...crumbs, "Forge"].filter(Boolean).join(" - ");
};
