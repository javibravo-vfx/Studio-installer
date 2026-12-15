.section .rsrc,"dr"
root:
.long 0,0
.short 0,0,0,4
.long 3
.long (icon_type-root)|0x80000000
.long 14
.long (group_type-root)|0x80000000
.long 16
.long (version_type-root)|0x80000000
.long 24
.long (manifest_type-root)|0x80000000
icon_type:
.long 0,0
.short 0,0,0,7
.long 1
.long (icon1_lang-root)|0x80000000
.long 2
.long (icon2_lang-root)|0x80000000
.long 3
.long (icon3_lang-root)|0x80000000
.long 4
.long (icon4_lang-root)|0x80000000
.long 5
.long (icon5_lang-root)|0x80000000
.long 6
.long (icon6_lang-root)|0x80000000
.long 7
.long (icon7_lang-root)|0x80000000
icon1_lang:
.long 0,0
.short 0,0,0,1
.long 1033
.long icon1_entry-root
icon2_lang:
.long 0,0
.short 0,0,0,1
.long 1033
.long icon2_entry-root
icon3_lang:
.long 0,0
.short 0,0,0,1
.long 1033
.long icon3_entry-root
icon4_lang:
.long 0,0
.short 0,0,0,1
.long 1033
.long icon4_entry-root
icon5_lang:
.long 0,0
.short 0,0,0,1
.long 1033
.long icon5_entry-root
icon6_lang:
.long 0,0
.short 0,0,0,1
.long 1033
.long icon6_entry-root
icon7_lang:
.long 0,0
.short 0,0,0,1
.long 1033
.long icon7_entry-root
icon1_entry:
.long root@IMGREL + (icon1_data-root)
.long icon1_end-icon1_data
.long 0,0
icon2_entry:
.long root@IMGREL + (icon2_data-root)
.long icon2_end-icon2_data
.long 0,0
icon3_entry:
.long root@IMGREL + (icon3_data-root)
.long icon3_end-icon3_data
.long 0,0
icon4_entry:
.long root@IMGREL + (icon4_data-root)
.long icon4_end-icon4_data
.long 0,0
icon5_entry:
.long root@IMGREL + (icon5_data-root)
.long icon5_end-icon5_data
.long 0,0
icon6_entry:
.long root@IMGREL + (icon6_data-root)
.long icon6_end-icon6_data
.long 0,0
icon7_entry:
.long root@IMGREL + (icon7_data-root)
.long icon7_end-icon7_data
.long 0,0
group_type:
.long 0,0
.short 0,0,0,1
.long 1
.long (group1_lang-root)|0x80000000
group1_lang:
.long 0,0
.short 0,0,0,1
.long 1033
.long group1_entry-root
group1_entry:
.long root@IMGREL + (group1_data-root)
.long group1_end-group1_data
.long 0,0
version_type:
.long 0,0
.short 0,0,0,1
.long 1
.long (version1_lang-root)|0x80000000
version1_lang:
.long 0,0
.short 0,0,0,1
.long 1033
.long version1_entry-root
version1_entry:
.long root@IMGREL + (version1_data-root)
.long version1_end-version1_data
.long 0,0
manifest_type:
.long 0,0
.short 0,0,0,1
.long 1
.long (manifest1_lang-root)|0x80000000
manifest1_lang:
.long 0,0
.short 0,0,0,1
.long 1033
.long manifest1_entry-root
manifest1_entry:
.long root@IMGREL + (manifest1_data-root)
.long manifest1_end-manifest1_data
.long 0,0
.p2align 2
icon1_data:
.incbin "icon16.png"
icon1_end:
.p2align 2
icon2_data:
.incbin "icon24.png"
icon2_end:
.p2align 2
icon3_data:
.incbin "icon32.png"
icon3_end:
.p2align 2
icon4_data:
.incbin "icon48.png"
icon4_end:
.p2align 2
icon5_data:
.incbin "icon64.png"
icon5_end:
.p2align 2
icon6_data:
.incbin "icon128.png"
icon6_end:
.p2align 2
icon7_data:
.incbin "icon256.png"
icon7_end:
.p2align 2
group1_data:
.incbin "group.bin"
group1_end:
.p2align 2
manifest1_data:
.incbin "app.manifest"
manifest1_end:

.p2align 2
version1_data:
.incbin "version_info.bin"
version1_end:
