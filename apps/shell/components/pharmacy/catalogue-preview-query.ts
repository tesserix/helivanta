import { queryOptions } from "@tanstack/react-query";
import {
  pharmacyKey,
  readPharmacyCatalogueLatestPreview,
  type PharmacyCataloguePreviewScope,
  type PharmacyCataloguePreviewSource,
} from "@helivanta/api";

export function cataloguePreviewQuery(
  scope: PharmacyCataloguePreviewScope,
  source: PharmacyCataloguePreviewSource,
) {
  return queryOptions({
    queryKey: pharmacyKey(
      scope,
      "catalogue",
      "preview-latest",
      scope.subject,
      source.id,
      source.file_id,
      source.sha256,
      source.source_version,
    ),
    queryFn: ({ signal }) => readPharmacyCatalogueLatestPreview(scope, source.id, signal),
    retry: false,
    gcTime: 0,
    staleTime: 0,
  });
}
