export const tabs = ["attributes", "pages", "links", "site"] as const;

export type Tab = (typeof tabs)[number];
