import { queryOptions } from '@tanstack/react-query';

import { fetchMe } from './requests';

export const sessionQueries = {
  all: () => ['session'] as const,
  me: () =>
    queryOptions({
      queryKey: [...sessionQueries.all(), 'me'] as const,
      queryFn: fetchMe,
      retry: false,
      staleTime: 5 * 60 * 1000,
      networkMode: 'always',
    }),
};
