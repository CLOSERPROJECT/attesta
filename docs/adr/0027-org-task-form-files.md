# Files from Task forms are uploaded first, then claimed by a Commit

**Status:** accepted

A Task form could only ask for a link, because Org had nowhere to put a file. A Commit body is limited to 1 MiB and its gates run again when two people save at once, so a file cannot travel inside it.

**Decision:** A **File field** is an ordinary form field that an Org Config declares. The file is uploaded on its own as soon as it is chosen. The Commit names the uploads it uses, and the Submission stores a reference to each one. The bytes live in MongoDB GridFS, behind a small store interface.

- **The Submission is the only record of what a file belongs to.** It lists the uploads it took, and the facts hold a reference: id, name, type, size and SHA-256. The upload itself carries no "in use" mark, so the two can never disagree.
- **The server writes the reference.** A Commit sends the ids; the server looks up the rest and ignores what the client says about a file.
- **An upload is taken once.** The write that saves the Submission checks it, so of two Submissions sent at the same moment only one gets the file. A failed Commit takes nothing, and the same form can be sent again.
- **An upload belongs to the person, Task, Job instance and field it was made for.** Another person cannot take it, and neither can another Task or the same Task of another Job instance. A form that starts a Job instance has none yet, so its uploads fit only a start.
- **Uploads that no Submission took are removed.** A Commit accepts an upload for 3 days, and the clean-up deletes it after 4. The day in between means that the clean-up never meets a Commit that is still running. Taking a file out of a form before sending it only drops it from the form.
- **One person can have 100 uploads that no Submission took,** counted over all their streams and Organizations. One more is refused until a Commit takes some or the clean-up deletes them. The count asks the Submissions, so it needs no mark on the upload either. A person's uploads are admitted one after the other, so two sent at the same moment cannot share the last place. Seeds have no limit.
- **To upload, a person needs a role that may complete the Task.** Whether the Task may be completed now is still decided at Commit.
- **To open a file that no Passport makes public, it must be shown by a Recap the person can read:** same Organization and Org stream, and a Submission or a touched entity of that Org stream instance holds it. Knowing an id opens nothing. An upload that is not part of a Submission cannot be opened, not even by its author.
- **The server decides the type from the content,** not from what the browser says. Only common image formats and PDF open in the browser; everything else, SVG and HTML included, is always downloaded.

What a file is for, which types are accepted, how many and whether one is required come from the Config. The platform has no notion of evidence, photo or certificate.

A file is private to the Organization until a **Passport** makes it public. If the Config puts a File field in the **Passport snapshot**, the Passport lists the file with its label, type, size and SHA-256.

- **The Config says which of these files anyone may open.** They open below the Digital Link of the Passport, by their SHA-256, without signing in. The Passport only lists the others.
- **Public is decided when the Passport is issued and stays so.** A later Config changes nothing about it. A file deleted from the store no longer opens.
- **The Organization that took a file decides about it.** A Passport can pass on a public file of a **Passport input**, but only when every Passport back to the Stage that took the file made it public.
- **Any other file is answered like one that does not exist,** so an address tells nothing about files that are not public.
- **The original file name is never public,** because names of people sit in it. A public file is called by its label.

**Considered options:** (1) Send the file inside the Commit — rejected: large bodies, no progress shown, and every retry sends it again. (2) Mark an upload as claimed in the file store — rejected: a crash between the two writes leaves a Submission without its file, or a file nobody can remove. (3) Keep only the id in the facts — rejected: the Submission would not say which content was submitted, and every reader would need a second lookup. (4) Delete an upload as soon as it is taken out of a form — rejected: it can race with a Commit sent from another tab. (5) Storage outside MongoDB — rejected for now: it is one more service to run and back up, and the store interface keeps the change small.

## Locked

- Uploads and Commit are separate, and the Submission says which uploads it took.
- Access follows what the viewer can already read, never the id alone. Only an issued Passport opens a file to everybody.
- The server decides the type. SVG and HTML never open in the browser.

## May change without a new ADR

The storage product behind the interface, the size limit, the 100 unused uploads, the 3 and 4 days, which types open in the browser, and how the field looks.
