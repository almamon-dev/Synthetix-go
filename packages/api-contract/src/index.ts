import createClient from "openapi-fetch";
import type { components, paths } from "./schema";

export type { paths, components };
export type Schemas = components["schemas"];

export function createErpApiClient(
  baseUrl: string,
  getHeaders: () => Record<string, string>,
  onResponse?: (response: Response) => void
) {
  const client = createClient<paths>({ baseUrl });
  client.use({
    onRequest({ request }) {
      const headers = getHeaders();
      for (const [key, value] of Object.entries(headers)) {
        if (value) {
          request.headers.set(key, value);
        }
      }
      return request;
    },
    onResponse({ response }) {
      onResponse?.(response);
      return response;
    },
  });
  return client;
}
