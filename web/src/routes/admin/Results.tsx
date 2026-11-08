import { useParams } from "react-router";
import { ResultEditorRoute } from "./results/Editor";
import { ResultList } from "./results/List";

export default function Results() {
  const { id } = useParams();
  return id === undefined ? <ResultList /> : <ResultEditorRoute id={id} />;
}
