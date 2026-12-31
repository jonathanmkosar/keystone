# 1127: A PDF's words are read here, with the standard library

December 31, 2026. P9-07. It takes the place of the part of [0381](0381-text-is-read-with-the-standard-library-and-a-pdf-is-sent-whole.md) that read no text from a PDF. [pdf-text.md](../pdf-text.md) has the rules.

| Choice | Taken | Instead of |
| --- | --- | --- |
| The reader | Written here, in some 2,900 lines | A library: a program from elsewhere, run on files from anywhere, to be watched for faults from then on |
| A tool on the computer | None | `pdftotext` or Apple's own. The two installs, Windows and Mac, would read differently, or not at all |
| A model that takes files | Still gets the file whole | The words alone. It sees the pictures and the layout too |
| When it is read | Once, when it is added | At each call |
| A file mostly in letters no font names | Refused, with the reason | Given with holes. Half-read words are worse than none |
| Rows or columns | Across, unless both sides are prose | Always down each column, which parts an amount from what it was for |
| A lock that needs no password | Opened | Refused. Most statements have one, and any reader opens it |

The worry in 0381 was a small reader that reads some PDFs and quietly misses others. So letters with no name are counted, and it was compared word by word with Apple's reader before it was used.

The largest upload went from 5 MB to 25 MB, and a project file from 1 MB to 25 MB. Statements and manuals are often over 5. The earlier limit was for images sent as they are, and since P9-06 a photo is made smaller first.
