const backdropScript = document.currentScript.src;
const backdropColumns = 600;
const backdropRows = 200;

const backdropPages = {
  person: "person",
  events: "event", event: "event",
  works: "work", creative: "work",
  places: "place", place: "place",
  organizations: "organization", organization: "organization",
  about: "about",
  entity: "single_event",
};
const backdropName = backdropPages[location.pathname.slice(1).split("-")[0]] || "home";

fetch(`/static/backdrop/${backdropName}.txt${new URL(backdropScript).search}`)
  .then(response => response.text())
  .then(text => {
    const lines = text.replace(/\n$/, "").split("\n");
    const width = Math.max(...lines.map(line => line.length));
    const rows = lines.map(line => line.padEnd(width).repeat(Math.ceil(backdropColumns / width)));
    document.getElementById("backdrop").textContent =
      Array.from({ length: backdropRows }, (_, index) => rows[index % rows.length]).join("\n");
  });
