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

export async function convertResourceName(name: string): Promise<string> {
  const response = await fetch(`/api/convert-resource-name?name=${encodeURIComponent(name)}`, {
    method: 'GET',
    headers: {
      'Content-Type': 'application/json',
    },
  });

  if (!response.ok) {
    throw new Error('Failed to convert resource name');
  }

  const data = await response.json();
  return data.singular;
}

// Update the fetchAutocompleteSuggestions function
export async function fetchAutocompleteSuggestions(query: string, position: number): Promise<string[]> {
  // Convert resource names in the query
  const convertedQuery = await convertQueryResourceNames(query);
  
  const response = await fetch(`/api/autocomplete?query=${encodeURIComponent(convertedQuery)}&position=${position}`, {
    method: 'GET',
    headers: {
      'Content-Type': 'application/json',
    },
  });

  if (!response.ok) {
    throw new Error('Failed to fetch autocomplete suggestions');
  }

  const data = await response.json();
  return data.suggestions;
}

// Helper function to convert resource names in the query
async function convertQueryResourceNames(query: string): Promise<string> {
  const regex = /\((\w+):(\w+)\)/g;
  const matches = query.match(regex);
  
  if (!matches) return query;

  for (const match of matches) {
    const [, , resourceName] = match.match(/\((\w+):(\w+)\)/) || [];
    if (resourceName) {
      const singularName = await convertResourceName(resourceName);
      query = query.replace(match, match.replace(resourceName, singularName));
    }
  }

  return query;
}