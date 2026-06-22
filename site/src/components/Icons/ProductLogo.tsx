import type { FC } from "react";
import { getApplicationName, getLogoURL } from "#/utils/appearance";
import { cn } from "#/utils/cn";
import { ExternalImage } from "../ExternalImage/ExternalImage";

/**
 * Enterprise customers can set a custom logo for their Forge application. Use
 * the custom logo wherever the Forge logo is used, if a custom one is provided.
 */
export const ProductLogo: FC<{ className?: string }> = ({ className }) => {
	const applicationName = getApplicationName();
	const logoURL = getLogoURL();

	return logoURL ? (
		<ExternalImage
			alt={applicationName}
			src={logoURL}
			// This prevents the browser from displaying the ugly error icon if the
			// image path is wrong or the user has not finished typing the URL.
			onError={(e) => {
				e.currentTarget.style.display = "none";
			}}
			onLoad={(e) => {
				e.currentTarget.style.display = "inline";
			}}
			className={cn("h-12 max-w-[200px] application-logo", className)}
		/>
	) : (
		<ForgeLogo className={cn("h-12", className)} />
	);
};

const ForgeLogo: FC<React.ComponentProps<"svg">> = ({
	className,
	...props
}) => (
	<svg
		// Prop order matters here: fill is easy to override, but all other local
		// props should stay locked down.
		fill="currentColor"
		{...props}
		className={cn("h-7 aspect-square text-content-primary", className)}
		viewBox="0 0 120 60"
		xmlns="http://www.w3.org/2000/svg"
	>
		<title>Forge logo</title>
		<path d="M0,0 L60,0 L60,13 L13,13 L13,26 L48,26 L48,39 L13,39 L13,60 L0,60 ZM74.5559,1.7728 L120,1.7728 L120,58.5299 L74.5559,58.5299 Z" />
	</svg>
);
