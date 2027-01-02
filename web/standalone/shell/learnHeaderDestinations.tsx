import { createContext, type ReactNode, useContext, useMemo } from 'react';
import { useNavRegistry } from './navRegistryContext';

const LearnHeaderDestinations = createContext<ReadonlySet<string>>(new Set());

export function LearnHeaderDestinationsProvider({
  visible,
  children,
}: {
  visible: boolean;
  children: ReactNode;
}) {
  const { primary } = useNavRegistry();
  const ids = useMemo(
    () =>
      new Set(
        visible
          ? primary.flatMap((item) => [item.id, ...(item.menu ?? []).map(({ id }) => id)])
          : [],
      ),
    [visible, primary],
  );
  return (
    <LearnHeaderDestinations.Provider value={ids}>{children}</LearnHeaderDestinations.Provider>
  );
}

export function useLearnHeaderDestinations() {
  return useContext(LearnHeaderDestinations);
}
