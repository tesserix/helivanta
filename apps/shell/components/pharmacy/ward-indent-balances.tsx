import type { WardIndent } from "@helivanta/api";

export function WardIndentBalances({ indent }: { indent: WardIndent }) {
  return (
    <div className="overflow-x-auto">
      <table className="w-full text-sm">
        <thead>
          <tr className="text-left">
            <th>Product</th>
            <th>Requested</th>
            <th>Issued</th>
            <th>Returned</th>
            <th>Outstanding</th>
          </tr>
        </thead>
        <tbody>
          {(indent.lines ?? []).map((line) => (
            <tr key={line.line_number}>
              <td>
                {line.brand_name} <span className="text-muted-foreground">{line.generic_name}</span>
              </td>
              <td>{line.requested_units}</td>
              <td>{line.issued_units}</td>
              <td>{line.returned_units}</td>
              <td>{line.requested_units - line.issued_units}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
