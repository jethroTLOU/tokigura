import data from '../model/data.json';
import { ChartAreaInteractive } from './ChartAreaInteractive';
import { DataTable } from './DataTable';
import { SectionCards } from './SectionCards';

export function HomePage() {
  return (
    <>
      <SectionCards />
      <div className="px-4 lg:px-6">
        <ChartAreaInteractive />
      </div>
      <DataTable data={data} />
    </>
  );
}
