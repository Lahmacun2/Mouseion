const backdropScript = document.currentScript.src;

const backdropPages = {
  person: "person",
  events: "event", event: "event",
  works: "work", creative: "work",
  places: "place", place: "place",
  organizations: "organization", organization: "organization",
  about: "about", legalnotice: "about", privacypolicy: "about",
  entity: "single_event",
};
const backdropName = backdropPages[location.pathname.slice(1).split("-")[0]] || "home";

fetch(`/static/backdrop/${backdropName}.txt${new URL(backdropScript).search}`)
  .then(response => response.text())
  .then(text => {
    document.getElementById("backdrop").textContent = text.replace(/\n$/, "");
  });
