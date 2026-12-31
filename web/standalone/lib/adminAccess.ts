export function canOpenAdminConsole(
  profile: { admin_role?: string | null; is_admin?: boolean } | null | undefined,
): boolean {
  if (!profile) return false;
  return Boolean(profile.is_admin || profile.admin_role?.trim());
}

export function canOpenJobs(
  profile: { admin_role?: string | null; is_admin?: boolean } | null | undefined,
  jobsForEveryone = true,
): boolean {
  return jobsForEveryone || canOpenAdminConsole(profile);
}

export function canOpenYouTubeStudio(
  profile: { admin_role?: string | null; is_admin?: boolean } | null | undefined,
  youtubeStudioEnabled = true,
): boolean {
  return Boolean(youtubeStudioEnabled && canOpenAdminConsole(profile));
}
