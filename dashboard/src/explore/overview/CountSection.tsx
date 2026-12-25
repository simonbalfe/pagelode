type Props = {
  title: string;
  counts: (readonly [string, number])[];
  className?: string;
  nameClass?: (name: string) => string;
};

export function CountSection({ title, counts, className, nameClass }: Props) {
  return (
    <section className={className}>
      <h2>{title}</h2>
      <table>
        <tbody>
          {counts.map(([name, count]) => (
            <tr key={name}>
              <td className={nameClass?.(name)}>{name}</td>
              <td className="num">{count}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </section>
  );
}
