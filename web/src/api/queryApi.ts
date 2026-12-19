export interface QueryResponse {
  result: string;
  graph: string;
  watch?: boolean;
  error?: string;
}

export async function executeQuery(query: string, readOnly = false): Promise<QueryResponse> {
  const response = await fetch('/api/query', {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
    },
    body: JSON.stringify({ query, readOnly }),
  });

  if (!response.ok) {
    const data = await response.json();
    throw new Error(data.error);
  }

  const data = await response.json();

  return data;
}

export async function loadTrace(target: string) {
  const response = await fetch(`/api/trace?target=${encodeURIComponent(target)}`);
  const data = await response.json();
  if (!response.ok) throw new Error(data.error);
  return data;
}

export async function fetchAutocompleteSuggestions(query: string, position: number): Promise<string[]> {
  // The server resolves kinds and counts Unicode code points up to the cursor.
  const prefix = query.slice(0, position);
  const response = await fetch(`/api/autocomplete?query=${encodeURIComponent(prefix)}&position=${Array.from(prefix).length}`);
  if (!response.ok) throw new Error('Failed to fetch autocomplete suggestions');
  return (await response.json()).suggestions;
}
