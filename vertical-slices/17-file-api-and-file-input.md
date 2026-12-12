# Vertical Slice 17: File API and File Input

With a string base for working with files I can implement a useful file API.

## Notes

- If file input gets too big I can bump the allocater's limit even more and maybe `mmap` it.